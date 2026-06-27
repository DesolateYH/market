package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type IndustryFundUseCase interface {
	Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error)
	ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error)
}

type IndustryFundHandler struct {
	useCase IndustryFundUseCase
}

func NewIndustryFundHandler(useCase IndustryFundUseCase) IndustryFundHandler {
	return IndustryFundHandler{useCase: useCase}
}

func (h IndustryFundHandler) ListIndustries(c *gin.Context) {
	industries := domain.Industries()
	out := make([]gin.H, 0, len(industries))
	for _, ind := range industries {
		out = append(out, gin.H{"key": ind.Key, "label": ind.Label})
	}
	c.JSON(http.StatusOK, gin.H{"industries": out})
}

func (h IndustryFundHandler) Get(c *gin.Context) {
	run, err := h.useCase.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeIndustryError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h IndustryFundHandler) ListRecent(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.useCase.ListRecent(c.Request.Context(), currentUserID(c), limit)
	if err != nil {
		writeIndustryError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func writeIndustryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidIndustry):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
