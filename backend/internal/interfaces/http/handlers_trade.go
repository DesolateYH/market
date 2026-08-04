package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type TradeUseCase interface {
	Create(ctx context.Context, userID, portfolioID string, cmd application.TradeCommand) (string, error)
	List(ctx context.Context, userID, portfolioID string) (application.TradeLedgerView, error)
	Update(ctx context.Context, userID, id string, cmd application.TradeCommand) error
	Delete(ctx context.Context, userID, id string) error
	ApplyCostBasis(ctx context.Context, userID, portfolioID string) (application.CostBasisApplyResult, error)
}

type TradeHandler struct {
	trades TradeUseCase
}

func NewTradeHandler(t TradeUseCase) TradeHandler {
	return TradeHandler{trades: t}
}

// tradePayload mirrors domain.Trade's json tags. Shares stays a pointer all the
// way through the boundary: bound to a float64 it would arrive as 0 for an absent
// key, which is a real share count and would drive the cost amortization.
type tradePayload struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Side      string   `json:"side"`
	TradeDate string   `json:"trade_date"`
	Amount    float64  `json:"amount"`
	Shares    *float64 `json:"shares"`
	Fee       float64  `json:"fee"`
	Note      string   `json:"note"`
}

func (p tradePayload) toCommand() application.TradeCommand {
	return application.TradeCommand{
		Code:      p.Code,
		Name:      p.Name,
		Side:      domain.TradeSide(p.Side),
		TradeDate: p.TradeDate,
		Amount:    p.Amount,
		Shares:    p.Shares,
		Fee:       p.Fee,
		Note:      p.Note,
	}
}

func (h TradeHandler) List(c *gin.Context) {
	view, err := h.trades.List(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h TradeHandler) Create(c *gin.Context) {
	var req tradePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	id, err := h.trades.Create(c.Request.Context(), currentUserID(c), c.Param("id"), req.toCommand())
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h TradeHandler) Update(c *gin.Context) {
	var req tradePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	if err := h.trades.Update(c.Request.Context(), currentUserID(c), c.Param("tradeId"), req.toCommand()); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h TradeHandler) Delete(c *gin.Context) {
	if err := h.trades.Delete(c.Request.Context(), currentUserID(c), c.Param("tradeId")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ApplyCostBasis is a POST rather than part of the ledger read because it rewrites
// the portfolio's holdings. The response says exactly what it touched, which the
// UI shows instead of a bare "已完成".
func (h TradeHandler) ApplyCostBasis(c *gin.Context) {
	result, err := h.trades.ApplyCostBasis(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
