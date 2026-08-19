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

// backupTradeReader reads the whole account's ledger in one go. Per-portfolio
// would work too, but the ledger is the one thing here that cannot be
// reconstructed from anywhere else — it is what the user typed in — so the export
// should not depend on iterating the portfolio list correctly.
type backupTradeReader interface {
	ListByUser(ctx context.Context, userID string) ([]domain.Trade, error)
}

// backupReportReader lists the report templates to carry over
// (application.ReportService).
type backupReportReader interface {
	ListTemplates(ctx context.Context, userID string) ([]domain.ReportTemplate, error)
}

// backupScheduleReader lists the scheduled jobs to carry over
// (application.ScheduleService).
type backupScheduleReader interface {
	List(ctx context.Context, userID string) ([]domain.ScheduledJob, error)
}

type BackupHandler struct {
	portfolios backupPortfolioReader
	watchlists backupWatchlistReader
	alerts     backupAlertReader
	trades     backupTradeReader
	reports    backupReportReader
	schedules  backupScheduleReader
}

func NewBackupHandler(p backupPortfolioReader, w backupWatchlistReader, a backupAlertReader, t backupTradeReader) BackupHandler {
	return BackupHandler{portfolios: p, watchlists: w, alerts: a, trades: t}
}

// WithConfig adds the report templates and scheduled jobs to the backup.
//
// Optional so the handler's existing construction and its tests keep working, and
// because a deployment without either service should export a smaller file rather
// than fail. Both are hand-authored configuration nobody wants to retype — which is
// the line this backup draws: authored settings in, generated history out.
func (h BackupHandler) WithConfig(reports backupReportReader, schedules backupScheduleReader) BackupHandler {
	h.reports, h.schedules = reports, schedules
	return h
}

type backupEnvelope struct {
	Version    int                `json:"version"`
	ExportedAt string             `json:"exported_at"`
	Portfolios []domain.Portfolio `json:"portfolios"`
	Watchlists []domain.Watchlist `json:"watchlists"`
	Alerts     []domain.AlertRule `json:"alerts"`
	// Trades was added after version 1 shipped. The version stays 1 on purpose:
	// restore hard-rejects anything else, so bumping it would make every existing
	// backup file unrestorable to buy nothing — an older file simply decodes with
	// no trades, which is exactly right. Report templates and scheduled jobs were
	// added later still, on the same terms.
	Trades          []domain.Trade          `json:"trades,omitempty"`
	ReportTemplates []domain.ReportTemplate `json:"report_templates,omitempty"`
	Schedules       []domain.ScheduledJob   `json:"schedules,omitempty"`
}

// Export downloads the signed-in user's authored configuration as one JSON file:
// portfolios and their holdings, the trade ledger, watchlists, alert rules, report
// templates and scheduled jobs. The per-portfolio export only covers one book at a
// time, which is no use as a backup of an account that has several.
//
// Generated history is deliberately out — analysis runs, verdicts, report files,
// snapshots, notifications, cached quotes. It is large, it is reproducible from the
// configuration above, and a "backup" that quietly included it would be a database
// dump wearing a smaller name. What the file does contain is stated beside the
// button, because a backup nobody can enumerate is one nobody can rely on.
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
	trades, err := h.trades.ListByUser(ctx, userID)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	var templates []domain.ReportTemplate
	if h.reports != nil {
		if templates, err = h.reports.ListTemplates(ctx, userID); err != nil {
			writeInternalError(c, err)
			return
		}
	}
	var schedules []domain.ScheduledJob
	if h.schedules != nil {
		if schedules, err = h.schedules.List(ctx, userID); err != nil {
			writeInternalError(c, err)
			return
		}
	}

	now := time.Now()
	c.Header("Content-Disposition", attachmentDisposition(fmt.Sprintf("market-backup-%s.json", now.Format("2006-01-02"))))
	c.JSON(http.StatusOK, backupEnvelope{
		Version:         1,
		ExportedAt:      now.Format(time.RFC3339),
		Portfolios:      portfolios,
		Watchlists:      watchlists,
		Alerts:          alerts,
		Trades:          trades,
		ReportTemplates: templates,
		Schedules:       schedules,
	})
}
