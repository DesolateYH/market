package httpapi

import (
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
}

func (h TaskHandler) EnqueuePortfolioAnalysis(c *gin.Context) {
	var req enqueueLabelRequest
	_ = c.ShouldBindJSON(&req) // label optional
	label := req.Label
	if label == "" {
		label = "组合分析"
	}
	id := h.registry.Enqueue(task.Spec{
		Type:        task.TypePortfolioAnalysis,
		Label:       label,
		UserID:      currentUserID(c),
		PortfolioID: c.Param("id"),
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueRecommendation(c *gin.Context) {
	var req enqueueLabelRequest
	_ = c.ShouldBindJSON(&req)
	label := req.Label
	if label == "" {
		label = "调仓建议"
	}
	id := h.registry.Enqueue(task.Spec{
		Type:        task.TypeRecommendation,
		Label:       label,
		UserID:      currentUserID(c),
		PortfolioID: c.Param("id"),
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueQuickAnalysis(c *gin.Context) {
	command, ok := bindAnalyzeCommand(c, h.settings, currentUserID(c))
	if !ok {
		return
	}
	id := h.registry.Enqueue(task.Spec{
		Type:   task.TypeQuickAnalysis,
		Label:  "快速分析",
		UserID: currentUserID(c),
		Quick: &task.QuickAnalysisSpec{
			Holdings:     command.Holdings,
			AIConfig:     command.AIConfig,
			SourceConfig: command.SourceConfig,
		},
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"tasks": h.registry.Snapshot()})
}

// Stream is the global task SSE endpoint. It writes on the request goroutine,
// reading from the broker subscription; it exits when the request context is
// canceled or the subscription channel closes. Reuses newSSEStream.
func (h TaskHandler) Stream(c *gin.Context) {
	stream := newSSEStream(c)
	sub, unsub := h.registry.Subscribe()
	defer unsub()

	stream.send("snapshot", gin.H{"tasks": h.registry.Snapshot()})

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sub:
			if !ok {
				return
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
	h.registry.Cancel(c.Param("id"))
	c.Status(http.StatusNoContent)
}

func (h TaskHandler) Retry(c *gin.Context) {
	newID, err := h.registry.Retry(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusConflict, "TASK_NOT_RETRYABLE", err.Error())
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": newID})
}

// Clear removes a single terminal task. Batch clearing of finished tasks is a
// separate route (ClearFinished) to avoid a Gin route conflict with /tasks/:id.
func (h TaskHandler) Clear(c *gin.Context) {
	if err := h.registry.Clear(c.Param("id")); err != nil {
		writeError(c, http.StatusConflict, "TASK_ACTIVE", err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h TaskHandler) ClearFinished(c *gin.Context) {
	h.registry.ClearFinished()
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
	id := h.registry.Enqueue(task.Spec{
		Type:     task.TypeIndustryRecommendation,
		Label:    label,
		UserID:   currentUserID(c),
		Industry: industry.Key,
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}
