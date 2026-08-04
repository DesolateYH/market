package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type RecommendationBacktestUseCase interface {
	BacktestRun(ctx context.Context, userID, runID string, horizonDays int) (application.RecommendationBacktest, error)
}

type BacktestHandler struct {
	useCase RecommendationBacktestUseCase
}

func NewBacktestHandler(useCase RecommendationBacktestUseCase) BacktestHandler {
	return BacktestHandler{useCase: useCase}
}

// Get answers GET /industry-recommendation-runs/:id/backtest?horizon=30.
//
// The backtest is scoped to one run rather than pooled across runs: the picks
// belong to a run, and the denominator the whole answer rests on ("N 只已到评估
// 时点 / 共 M 只推荐") is that run's pick count. Pooling runs of different
// industries and dates would change what the average means without changing its
// name, so if a cross-run view is wanted later it needs to be its own thing with
// its own stated denominator, not this endpoint with a wider filter.
func (h BacktestHandler) Get(c *gin.Context) {
	horizon, ok := parseBacktestHorizon(c.Query("horizon"))
	if !ok {
		// Falling back to the default here would answer a 30-day question while the
		// caller believes they asked a different one.
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "horizon 需为交易日数（正整数）")
		return
	}
	result, err := h.useCase.BacktestRun(c.Request.Context(), currentUserID(c), c.Param("id"), horizon)
	if err != nil {
		writeBacktestError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// parseBacktestHorizon maps an absent horizon to 0, meaning "the service's
// default". Unlike parseLimit it rejects garbage instead of substituting a
// default, because the horizon is part of what the answer claims to be.
func parseBacktestHorizon(raw string) (int, bool) {
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func writeBacktestError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidBacktest):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}
