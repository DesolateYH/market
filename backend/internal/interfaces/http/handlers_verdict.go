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

type VerdictUseCase interface {
	ListByRun(ctx context.Context, userID, runID string) ([]domain.Verdict, error)
	ListByCode(ctx context.Context, userID, code string, limit int) ([]domain.Verdict, error)
	Scorecard(ctx context.Context, userID string, windowDays int) (application.VerdictScorecardResult, error)
}

type VerdictHandler struct {
	useCase VerdictUseCase
}

func NewVerdictHandler(useCase VerdictUseCase) VerdictHandler {
	return VerdictHandler{useCase: useCase}
}

// ListByRun returns one analysis's structured judgements.
func (h VerdictHandler) ListByRun(c *gin.Context) {
	verdicts, err := h.useCase.ListByRun(c.Request.Context(), currentUserID(c), c.Param("runId"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", "分析记录不存在")
			return
		}
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"verdicts": verdicts})
}

// ListByCode returns one asset's judgement history.
func (h VerdictHandler) ListByCode(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请提供代码")
		return
	}
	limit, err := optionalPositiveInt(c.Query("limit"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "limit 需为正整数")
		return
	}
	verdicts, err := h.useCase.ListByCode(c.Request.Context(), currentUserID(c), code, limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"verdicts": verdicts})
}

// Scorecard settles every judgement in the window against what the price did.
//
// An out-of-range window is a 400 rather than a silent fall back to the default:
// the window is part of what the answer means, and quietly answering a different
// question is worse than refusing this one.
func (h VerdictHandler) Scorecard(c *gin.Context) {
	windowDays, err := optionalPositiveInt(c.Query("days"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "days 需为正整数")
		return
	}
	result, err := h.useCase.Scorecard(c.Request.Context(), currentUserID(c), windowDays)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidBacktest) {
			writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
			return
		}
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// optionalPositiveInt reads a query parameter that may be absent (0) but must be
// a positive integer when present.
func optionalPositiveInt(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid")
	}
	return value, nil
}
