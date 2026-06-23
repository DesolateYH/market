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

type PortfolioManagementUseCase interface {
	Create(ctx context.Context, userID string, cmd application.CreatePortfolioCommand) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
	Update(ctx context.Context, userID, id string, cmd application.UpdatePortfolioCommand) error
	Delete(ctx context.Context, userID, id string) error
}

// AnalysisUseCase triggers a persisted analysis run.
type AnalysisUseCase interface {
	RunAndPersist(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy, onProgress ...func(domain.AnalysisProgress)) (string, error)
}

// AnalysisHistoryReader reads persisted runs.
type AnalysisHistoryReader interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]repository.RunSummary, error)
	Get(ctx context.Context, userID, id string) (domain.AnalysisRun, error)
	Delete(ctx context.Context, userID, id string) error
}

type PortfolioHandler struct {
	portfolios PortfolioManagementUseCase
	analysis   AnalysisUseCase
	history    AnalysisHistoryReader
}

func NewPortfolioHandler(p PortfolioManagementUseCase, a AnalysisUseCase, h AnalysisHistoryReader) PortfolioHandler {
	return PortfolioHandler{portfolios: p, analysis: a, history: h}
}

type holdingPayload struct {
	Code          string  `json:"code"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}

type portfolioPayload struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	CashAmount  float64          `json:"cash_amount"`
	RiskProfile string           `json:"risk_profile"`
	Holdings    []holdingPayload `json:"holdings"`
}

func toDomainHoldings(in []holdingPayload) []domain.Holding {
	out := make([]domain.Holding, 0, len(in))
	for _, h := range in {
		out = append(out, domain.Holding{
			Code:          h.Code,
			Amount:        h.Amount,
			CostAmount:    h.CostAmount,
			YesterdayGain: h.YesterdayGain,
			HoldingGain:   h.HoldingGain,
		})
	}
	return out
}

type portfolioListItem struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	CashAmount    float64 `json:"cash_amount"`
	RiskProfile   string  `json:"risk_profile"`
	HoldingsCount int     `json:"holdings_count"`
	CreatedAt     int64   `json:"created_at"`
	UpdatedAt     int64   `json:"updated_at"`
}

func (h PortfolioHandler) List(c *gin.Context) {
	uid := currentUserID(c)
	items, err := h.portfolios.List(c.Request.Context(), uid)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	out := make([]portfolioListItem, 0, len(items))
	for _, p := range items {
		out = append(out, portfolioListItem{
			ID: p.ID, Name: p.Name, Description: p.Description,
			CashAmount: p.CashAmount, RiskProfile: string(p.RiskProfile.Normalized()),
			HoldingsCount: len(p.Holdings),
			CreatedAt:     p.CreatedAt.Unix(), UpdatedAt: p.UpdatedAt.Unix(),
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h PortfolioHandler) Create(c *gin.Context) {
	var req portfolioPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.portfolios.Create(c.Request.Context(), currentUserID(c), application.CreatePortfolioCommand{
		Name: req.Name, Description: req.Description, CashAmount: req.CashAmount,
		RiskProfile: domain.RiskProfile(req.RiskProfile), Holdings: toDomainHoldings(req.Holdings),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h PortfolioHandler) Get(c *gin.Context) {
	p, err := h.portfolios.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h PortfolioHandler) Update(c *gin.Context) {
	var req portfolioPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	err := h.portfolios.Update(c.Request.Context(), currentUserID(c), c.Param("id"), application.UpdatePortfolioCommand{
		Name: req.Name, Description: req.Description, CashAmount: req.CashAmount,
		RiskProfile: domain.RiskProfile(req.RiskProfile), Holdings: toDomainHoldings(req.Holdings),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h PortfolioHandler) Delete(c *gin.Context) {
	if err := h.portfolios.Delete(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h PortfolioHandler) Analyze(c *gin.Context) {
	runID, err := h.analysis.RunAndPersist(c.Request.Context(), currentUserID(c), c.Param("id"), domain.TriggeredByManual)
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run_id": runID})
}

func (h PortfolioHandler) ListRuns(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.history.ListByPortfolio(c.Request.Context(), currentUserID(c), c.Param("id"), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h PortfolioHandler) GetRun(c *gin.Context) {
	run, err := h.history.Get(c.Request.Context(), currentUserID(c), c.Param("runId"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h PortfolioHandler) DeleteRun(c *gin.Context) {
	if err := h.history.Delete(c.Request.Context(), currentUserID(c), c.Param("runId")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// writePortfolioError maps not-found sentinels to 404, validation to 400, else 500.
func writePortfolioError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound),
		errors.Is(err, application.ErrPortfolioNotFound),
		errors.Is(err, application.ErrWatchlistNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidHolding),
		errors.Is(err, domain.ErrInvalidPortfolio):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}

func parseLimit(raw string, def int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	const maxLimit = 1000
	if n > maxLimit {
		return maxLimit
	}
	return n
}
