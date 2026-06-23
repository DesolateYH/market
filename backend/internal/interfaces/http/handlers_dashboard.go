package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

type DashboardUseCase interface {
	GetOverview(ctx context.Context, userID string) (application.Overview, error)
}

type DashboardHandler struct {
	dashboard DashboardUseCase
}

func NewDashboardHandler(d DashboardUseCase) DashboardHandler { return DashboardHandler{dashboard: d} }

func (h DashboardHandler) Overview(c *gin.Context) {
	ov, err := h.dashboard.GetOverview(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, ov)
}
