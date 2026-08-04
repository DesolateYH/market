package httpapi

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type restorePortfolioWriter interface {
	Create(ctx context.Context, userID string, cmd application.CreatePortfolioCommand) (string, error)
}

type restoreWatchlistWriter interface {
	Create(ctx context.Context, userID string, cmd application.WatchlistCommand) (string, error)
}

type restoreAlertWriter interface {
	CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error)
}

type restoreTradeWriter interface {
	Create(ctx context.Context, userID, portfolioID string, cmd application.TradeCommand) (string, error)
}

type RestoreHandler struct {
	portfolios restorePortfolioWriter
	watchlists restoreWatchlistWriter
	alerts     restoreAlertWriter
	trades     restoreTradeWriter
}

func NewRestoreHandler(p restorePortfolioWriter, w restoreWatchlistWriter, a restoreAlertWriter, t restoreTradeWriter) RestoreHandler {
	return RestoreHandler{portfolios: p, watchlists: w, alerts: a, trades: t}
}

type restoreResult struct {
	Portfolios int      `json:"portfolios"`
	Watchlists int      `json:"watchlists"`
	Alerts     int      `json:"alerts"`
	Trades     int      `json:"trades"`
	Skipped    []string `json:"skipped"`
}

// Restore re-creates the contents of a backup file. It only ever adds: nothing
// existing is overwritten or deleted, so a restore into a non-empty account
// leaves duplicates rather than losing anything.
func (h RestoreHandler) Restore(c *gin.Context) {
	var in backupEnvelope
	if err := c.ShouldBindJSON(&in); err != nil {
		// The decoder's own text names the server's struct fields; the log gets it.
		log.Printf("bad backup body: %s: %v", c.Request.URL.Path, err)
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "备份文件格式不正确，请确认是本服务导出的文件")
		return
	}
	if in.Version != 1 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR",
			fmt.Sprintf("不支持的备份版本 %d（本服务支持 1）", in.Version))
		return
	}

	userID := currentUserID(c)
	ctx := c.Request.Context()
	result := restoreResult{Skipped: []string{}}
	// Rules reference a portfolio by id, and the restored portfolios get fresh
	// ones — carry the old id forward so the rules land on the right book.
	newPortfolioID := map[string]string{}

	for _, p := range in.Portfolios {
		id, err := h.portfolios.Create(ctx, userID, application.CreatePortfolioCommand{
			Name:        p.Name,
			Description: p.Description,
			CashAmount:  p.CashAmount,
			RiskProfile: p.RiskProfile,
			Holdings:    p.Holdings,
		})
		if err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("组合「%s」：%v", p.Name, err))
			continue
		}
		if p.ID != "" {
			newPortfolioID[p.ID] = id
		}
		result.Portfolios++
	}

	for _, w := range in.Watchlists {
		if _, err := h.watchlists.Create(ctx, userID, application.WatchlistCommand{Name: w.Name, Items: w.Items}); err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("观察名单「%s」：%v", w.Name, err))
			continue
		}
		result.Watchlists++
	}

	for _, a := range in.Alerts {
		mapped, ok := newPortfolioID[a.PortfolioID]
		if !ok {
			result.Skipped = append(result.Skipped, fmt.Sprintf("告警「%s」：备份里没有它所属的组合", a.Name))
			continue
		}
		rule := a
		rule.ID = ""
		rule.PortfolioID = mapped
		rule.LastTriggeredAt = nil
		if _, err := h.alerts.CreateRule(ctx, userID, rule); err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("告警「%s」：%v", a.Name, err))
			continue
		}
		result.Alerts++
	}

	for _, trade := range in.Trades {
		mapped, ok := newPortfolioID[trade.PortfolioID]
		if !ok {
			result.Skipped = append(result.Skipped,
				fmt.Sprintf("流水「%s %s %s」：备份里没有它所属的组合", trade.TradeDate, trade.Side.Label(), trade.Code))
			continue
		}
		if _, err := h.trades.Create(ctx, userID, mapped, application.TradeCommand{
			Code:      trade.Code,
			Name:      trade.Name,
			Side:      trade.Side,
			TradeDate: trade.TradeDate,
			Amount:    trade.Amount,
			Shares:    trade.Shares,
			Fee:       trade.Fee,
			Note:      trade.Note,
		}); err != nil {
			result.Skipped = append(result.Skipped,
				fmt.Sprintf("流水「%s %s %s」：%v", trade.TradeDate, trade.Side.Label(), trade.Code, err))
			continue
		}
		result.Trades++
	}

	c.JSON(http.StatusOK, result)
}
