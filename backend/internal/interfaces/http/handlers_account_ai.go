package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

// AccountAIUseCase is implemented by application.SettingsService.
type AccountAIUseCase interface {
	AIConfigViewFor(ctx context.Context, userID string) (application.AIConfigView, error)
	UpdateAIConfig(ctx context.Context, userID string, patch application.AIConfigUpdate) error
}

type AccountAIHandler struct {
	useCase AccountAIUseCase
}

func NewAccountAIHandler(useCase AccountAIUseCase) AccountAIHandler {
	return AccountAIHandler{useCase: useCase}
}

func (h AccountAIHandler) Get(c *gin.Context) {
	view, err := h.useCase.AIConfigViewFor(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h AccountAIHandler) Put(c *gin.Context) {
	var patch application.AIConfigUpdate
	if err := c.ShouldBindJSON(&patch); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.useCase.UpdateAIConfig(c.Request.Context(), c.Param("id"), patch); err != nil {
		writeSettingsError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
