package httpapi

import (
	"net/http"

	"market-backend/internal/application/task"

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
		PortfolioID: c.Param("id"),
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueQuickAnalysis(c *gin.Context) {
	command, ok := bindAnalyzeCommand(c, h.settings)
	if !ok {
		return
	}
	id := h.registry.Enqueue(task.Spec{
		Type:  task.TypeQuickAnalysis,
		Label: "快速分析",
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
