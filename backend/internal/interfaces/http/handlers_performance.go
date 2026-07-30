package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type PerformanceUseCase interface {
	Series(ctx context.Context, userID, portfolioID, rng, benchmarkCode string) (application.Performance, error)
}

// PerformancePortfolios confirms the portfolio exists and belongs to the caller
// (repository.PortfolioRepository). The series itself is built from completed
// runs, of which a missing portfolio has none — indistinguishable from a real
// portfolio nobody has analysed yet.
type PerformancePortfolios interface {
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
}

type PerformanceHandler struct {
	perf       PerformanceUseCase
	portfolios PerformancePortfolios
}

func NewPerformanceHandler(p PerformanceUseCase, portfolios PerformancePortfolios) PerformanceHandler {
	return PerformanceHandler{perf: p, portfolios: portfolios}
}

func (h PerformanceHandler) Get(c *gin.Context) {
	if h.portfolios != nil {
		if _, err := h.portfolios.Get(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
				return
			}
			writeInternalError(c, err)
			return
		}
	}
	rng := c.Query("range")
	if rng == "" {
		rng = "all"
	}
	perf, err := h.perf.Series(c.Request.Context(), currentUserID(c), c.Param("id"), rng, c.Query("benchmark"))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, perf)
}

// ListBenchmarks tells the client which indices it may ask for, so the choices
// stay in one place instead of being duplicated in the UI.
func (h PerformanceHandler) ListBenchmarks(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"benchmarks": domain.Benchmarks()})
}
