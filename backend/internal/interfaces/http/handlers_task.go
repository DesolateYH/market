package httpapi

import (
	"errors"
	"net/http"

	"market-backend/internal/application/task"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type TaskHandler struct {
	registry *task.Registry
	settings SettingsUseCase // for quick-analysis secret merge; may be nil in tests
}

func NewTaskHandler(registry *task.Registry, settings SettingsUseCase) TaskHandler {
	return TaskHandler{registry: registry, settings: settings}
}

type enqueueLabelRequest struct {
	Label string `json:"label"`
	// Mode is "standard" (default) or "debate". Debate costs three model calls,
	// so it is opt-in per run — never a setting a scheduled job inherits.
	Mode string `json:"mode"`
}

// writeTaskEnqueueError turns a rejected enqueue into a response the UI can
// show. A full queue is a "come back in a moment", not a client mistake.
func writeTaskEnqueueError(c *gin.Context, err error) {
	if errors.Is(err, task.ErrQueueFull) {
		writeError(c, http.StatusServiceUnavailable, "TASK_QUEUE_FULL", "排队的任务太多，请稍后再试")
		return
	}
	writeInternalError(c, err)
}

func (h TaskHandler) EnqueuePortfolioAnalysis(c *gin.Context) {
	var req enqueueLabelRequest
	_ = c.ShouldBindJSON(&req) // label optional
	mode := domain.AnalysisMode(req.Mode).Normalized()
	if !mode.Valid() {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "分析模式只能是 standard 或 debate")
		return
	}
	label := req.Label
	if label == "" {
		label = "组合分析"
		if mode == domain.AnalysisModeDebate {
			label = "组合分析（深度）"
		}
	}
	id, err := h.registry.EnqueueChecked(task.Spec{
		Type:        task.TypePortfolioAnalysis,
		Label:       label,
		UserID:      currentUserID(c),
		PortfolioID: c.Param("id"),
		Mode:        mode,
	})
	if err != nil {
		writeTaskEnqueueError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueRecommendation(c *gin.Context) {
	var req enqueueLabelRequest
	_ = c.ShouldBindJSON(&req)
	label := req.Label
	if label == "" {
		label = "调仓建议"
	}
	id, err := h.registry.EnqueueChecked(task.Spec{
		Type:        task.TypeRecommendation,
		Label:       label,
		UserID:      currentUserID(c),
		PortfolioID: c.Param("id"),
	})
	if err != nil {
		writeTaskEnqueueError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueQuickAnalysis(c *gin.Context) {
	command, ok := bindAnalyzeCommand(c, h.settings, currentUserID(c))
	if !ok {
		return
	}
	id, err := h.registry.EnqueueChecked(task.Spec{
		Type:   task.TypeQuickAnalysis,
		Label:  "快速分析",
		UserID: currentUserID(c),
		Quick: &task.QuickAnalysisSpec{
			Holdings:     command.Holdings,
			AIConfig:     command.AIConfig,
			SourceConfig: command.SourceConfig,
		},
	})
	if err != nil {
		writeTaskEnqueueError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"tasks": h.registry.SnapshotFor(currentUserID(c))})
}

// Stream is the task SSE endpoint. It writes on the request goroutine, reading
// from the broker subscription; it exits when the request context is canceled or
// the subscription channel closes. Reuses newSSEStream.
//
// The broker is process-wide, so every event has to be filtered against the
// subscriber: without that, one account watches another's analyses go by,
// complete with their portfolio ids and raw error strings.
func (h TaskHandler) Stream(c *gin.Context) {
	userID := currentUserID(c)
	stream := newSSEStream(c)
	sub, unsub := h.registry.Subscribe()
	defer unsub()

	stream.send("snapshot", gin.H{"tasks": h.registry.SnapshotFor(userID)})

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sub:
			if !ok {
				return
			}
			if ev.Task.UserID != userID {
				continue
			}
			if ev.Removed {
				stream.send("removed", gin.H{"id": ev.Task.ID})
			} else {
				stream.send("task", ev.Task)
			}
		}
	}
}

func (h TaskHandler) Cancel(c *gin.Context) {
	if err := h.registry.CancelFor(currentUserID(c), c.Param("id")); err != nil {
		writeError(c, http.StatusNotFound, "NOT_FOUND", "任务不存在")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h TaskHandler) Retry(c *gin.Context) {
	newID, err := h.registry.RetryFor(currentUserID(c), c.Param("id"))
	switch {
	case errors.Is(err, task.ErrTaskNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "任务不存在")
		return
	case err != nil:
		writeError(c, http.StatusConflict, "TASK_NOT_RETRYABLE", err.Error())
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": newID})
}

// Clear removes a single terminal task. Batch clearing of finished tasks is a
// separate route (ClearFinished) to avoid a Gin route conflict with /tasks/:id.
func (h TaskHandler) Clear(c *gin.Context) {
	err := h.registry.ClearFor(currentUserID(c), c.Param("id"))
	switch {
	case errors.Is(err, task.ErrTaskNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "任务不存在")
		return
	case err != nil:
		writeError(c, http.StatusConflict, "TASK_ACTIVE", err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h TaskHandler) ClearFinished(c *gin.Context) {
	h.registry.ClearFinishedFor(currentUserID(c))
	c.Status(http.StatusNoContent)
}

type enqueueIndustryRequest struct {
	Industry string `json:"industry"`
	Label    string `json:"label"`
}

func (h TaskHandler) EnqueueIndustryRecommendation(c *gin.Context) {
	var req enqueueIndustryRequest
	_ = c.ShouldBindJSON(&req)
	industry, ok := domain.FindIndustry(req.Industry)
	if !ok {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "unknown industry: "+req.Industry)
		return
	}
	label := req.Label
	if label == "" {
		label = "基金发现 · " + industry.Label
	}
	id, err := h.registry.EnqueueChecked(task.Spec{
		Type:     task.TypeIndustryRecommendation,
		Label:    label,
		UserID:   currentUserID(c),
		Industry: industry.Key,
	})
	if err != nil {
		writeTaskEnqueueError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}
