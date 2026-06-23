package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

type PerformanceUseCase interface {
	Series(ctx context.Context, userID, portfolioID, rng string) (application.Performance, error)
}

type PerformanceHandler struct {
	perf PerformanceUseCase
}

func NewPerformanceHandler(p PerformanceUseCase) PerformanceHandler {
	return PerformanceHandler{perf: p}
}

func (h PerformanceHandler) Get(c *gin.Context) {
	rng := c.Query("range")
	if rng == "" {
		rng = "all"
	}
	perf, err := h.perf.Series(c.Request.Context(), currentUserID(c), c.Param("id"), rng)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, perf)
}
