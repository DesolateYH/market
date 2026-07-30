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

type RecommendationUseCase interface {
	Generate(ctx context.Context, userID string, args application.GenerateRecommendationArgs) (string, error)
	ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]repository.RecommendationRunSummary, error)
	Get(ctx context.Context, userID, id string) (domain.RecommendationRun, error)
	Execute(ctx context.Context, userID, id string) error
}

type RecommendationHandler struct {
	useCase    RecommendationUseCase
	portfolios PerformancePortfolios
}

// NewRecommendationHandler takes a portfolio reader so a portfolio-scoped list
// can tell "this portfolio has no recommendations" from "this portfolio does not
// exist"; the list itself cannot, since a missing portfolio has none either. Nil
// skips the check.
func NewRecommendationHandler(useCase RecommendationUseCase, portfolios PerformancePortfolios) RecommendationHandler {
	return RecommendationHandler{useCase: useCase, portfolios: portfolios}
}

func (h RecommendationHandler) Generate(c *gin.Context) {
	id, err := h.useCase.Generate(c.Request.Context(), currentUserID(c), application.GenerateRecommendationArgs{
		PortfolioID: c.Param("id"),
		TriggeredBy: domain.TriggeredByManual,
	})
	if err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h RecommendationHandler) ListByPortfolio(c *gin.Context) {
	if !portfolioExists(c, h.portfolios) {
		return
	}
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.useCase.ListByPortfolio(c.Request.Context(), currentUserID(c), c.Param("id"), limit)
	if err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h RecommendationHandler) Get(c *gin.Context) {
	run, err := h.useCase.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h RecommendationHandler) Execute(c *gin.Context) {
	if err := h.useCase.Execute(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func writeRecommendationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound), errors.Is(err, application.ErrPortfolioNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, application.ErrRecommendationConflict), errors.Is(err, repository.ErrConflict):
		writeError(c, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrInvalidPortfolio), errors.Is(err, domain.ErrInvalidHolding), errors.Is(err, domain.ErrInvalidRecommendation):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}
