package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// Readers for the three things worth keeping: what you hold, what you watch,
// and what you asked to be told about. Narrow interfaces so the handler can be
// tested without the services behind them.
type backupPortfolioReader interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

type backupWatchlistReader interface {
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
}

type backupAlertReader interface {
	ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
}

type BackupHandler struct {
	portfolios backupPortfolioReader
	watchlists backupWatchlistReader
	alerts     backupAlertReader
}

func NewBackupHandler(p backupPortfolioReader, w backupWatchlistReader, a backupAlertReader) BackupHandler {
	return BackupHandler{portfolios: p, watchlists: w, alerts: a}
}

type backupEnvelope struct {
	Version    int                `json:"version"`
	ExportedAt string             `json:"exported_at"`
	Portfolios []domain.Portfolio `json:"portfolios"`
	Watchlists []domain.Watchlist `json:"watchlists"`
	Alerts     []domain.AlertRule `json:"alerts"`
}

// Export downloads everything the signed-in user owns as one JSON file. The
// per-portfolio export only covers one book at a time, which is no use as a
// backup of an account that has several.
func (h BackupHandler) Export(c *gin.Context) {
	userID := currentUserID(c)
	ctx := c.Request.Context()

	portfolios, err := h.portfolios.List(ctx, userID)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	watchlists, err := h.watchlists.List(ctx, userID)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	// "" = every portfolio's rules.
	alerts, err := h.alerts.ListRules(ctx, userID, "")
	if err != nil {
		writeInternalError(c, err)
		return
	}

	now := time.Now()
	c.Header("Content-Disposition", attachmentDisposition(fmt.Sprintf("market-backup-%s.json", now.Format("2006-01-02"))))
	c.JSON(http.StatusOK, backupEnvelope{
		Version:    1,
		ExportedAt: now.Format(time.RFC3339),
		Portfolios: portfolios,
		Watchlists: watchlists,
		Alerts:     alerts,
	})
}
