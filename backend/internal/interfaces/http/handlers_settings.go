package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type SettingsUseCase interface {
	View(ctx context.Context) (application.SettingsView, error)
	UpdateAIConfig(ctx context.Context, patch application.AIConfigUpdate) error
	UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error
}

type SettingsHandler struct {
	useCase SettingsUseCase
}

func (h SettingsHandler) Get(c *gin.Context) {
	view, err := h.useCase.View(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, view)
}

type updateSettingsRequest struct {
	AIConfig     *application.AIConfigUpdate `json:"ai_config,omitempty"`
	SourceConfig *domain.SourceConfig        `json:"source_config,omitempty"`
}

func (h SettingsHandler) Put(c *gin.Context) {
	var req updateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	ctx := c.Request.Context()
	if req.AIConfig != nil {
		if err := h.useCase.UpdateAIConfig(ctx, *req.AIConfig); err != nil {
			writeMappedError(c, err)
			return
		}
	}
	if req.SourceConfig != nil {
		if err := h.useCase.UpdateSourceConfig(ctx, *req.SourceConfig); err != nil {
			writeMappedError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}
