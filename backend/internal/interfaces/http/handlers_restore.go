package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"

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

// restoreReportWriter re-creates a report template (application.ReportService).
type restoreReportWriter interface {
	CreateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) (string, error)
}

// restoreScheduleWriter re-creates a scheduled job (application.ScheduleService).
type restoreScheduleWriter interface {
	Create(ctx context.Context, userID string, cmd application.CreateScheduleCommand) (string, error)
}

type RestoreHandler struct {
	portfolios restorePortfolioWriter
	watchlists restoreWatchlistWriter
	alerts     restoreAlertWriter
	trades     restoreTradeWriter
	reports    restoreReportWriter
	schedules  restoreScheduleWriter
}

func NewRestoreHandler(p restorePortfolioWriter, w restoreWatchlistWriter, a restoreAlertWriter, t restoreTradeWriter) RestoreHandler {
	return RestoreHandler{portfolios: p, watchlists: w, alerts: a, trades: t}
}

// WithConfig enables restoring report templates and scheduled jobs. Optional for
// the same reason as the export side: a file carrying them into a deployment
// without the services says so per entry rather than failing the whole restore.
func (h RestoreHandler) WithConfig(reports restoreReportWriter, schedules restoreScheduleWriter) RestoreHandler {
	h.reports, h.schedules = reports, schedules
	return h
}

type restoreResult struct {
	Portfolios      int      `json:"portfolios"`
	Watchlists      int      `json:"watchlists"`
	Alerts          int      `json:"alerts"`
	Trades          int      `json:"trades"`
	ReportTemplates int      `json:"report_templates"`
	Schedules       int      `json:"schedules"`
	Skipped         []string `json:"skipped"`
}

// Restore re-creates the contents of a backup file. It only ever adds: nothing
// existing is overwritten or deleted, so a restore into a non-empty account
// leaves duplicates rather than losing anything.
func (h RestoreHandler) Restore(c *gin.Context) {
	// Read once into raw keys, so a section this build does not know about can be
	// named rather than silently dropped. The version is pinned at 1 forever (see
	// backupEnvelope), which means a file from a newer build is indistinguishable
	// from one this build wrote — and would otherwise restore partially and report
	// success.
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBackupBytes))
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "备份文件读取失败")
		return
	}
	var in backupEnvelope
	if err := json.Unmarshal(raw, &in); err != nil {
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
	for _, section := range unknownBackupSections(raw) {
		result.Skipped = append(result.Skipped,
			fmt.Sprintf("备份里的「%s」本服务不认识，没有恢复（文件可能来自更新的版本）", section))
	}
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

	// Templates before schedules: a 生成报表 job targets a template, so the new
	// template ids have to exist before a job can be pointed at one.
	newTemplateID := map[string]string{}
	for _, t := range in.ReportTemplates {
		if h.reports == nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("报表模板「%s」：本服务未启用报表功能", t.Name))
			continue
		}
		template := t
		template.ID = ""
		// The template names the books it covers, and those ids are all new. A book
		// missing from the backup is dropped from the list rather than carried as a
		// stale id: the template would then quietly report on nothing.
		mapped := make([]string, 0, len(t.PortfolioIDs))
		var lost int
		for _, old := range t.PortfolioIDs {
			if id, ok := newPortfolioID[old]; ok {
				mapped = append(mapped, id)
			} else {
				lost++
			}
		}
		template.PortfolioIDs = mapped
		id, err := h.reports.CreateTemplate(ctx, userID, template)
		if err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("报表模板「%s」：%v", t.Name, err))
			continue
		}
		if lost > 0 {
			// Restored, but not the same template: say so rather than let it look
			// like a clean carry-over.
			result.Skipped = append(result.Skipped,
				fmt.Sprintf("报表模板「%s」：已恢复，但备份里缺 %d 个它覆盖的组合，那几本没有带过来", t.Name, lost))
		}
		if t.ID != "" {
			newTemplateID[t.ID] = id
		}
		result.ReportTemplates++
	}

	for _, job := range in.Schedules {
		if h.schedules == nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("定时任务「%s」：本服务未启用定时任务", job.Name))
			continue
		}
		payload, err := domain.RemapPayloadIDs(job.Kind, job.Payload, newPortfolioID, newTemplateID)
		if err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("定时任务「%s」：%v", job.Name, err))
			continue
		}
		if _, err := h.schedules.Create(ctx, userID, application.CreateScheduleCommand{
			Name: job.Name, Kind: job.Kind, CronExpr: job.CronExpr, Payload: payload,
			// Enabled as it was: a schedule someone had switched off should stay off,
			// and one they were relying on should start running again without their
			// having to remember which.
			Enabled: job.Enabled,
		}); err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("定时任务「%s」：%v", job.Name, err))
			continue
		}
		result.Schedules++
	}

	c.JSON(http.StatusOK, result)
}

// maxBackupBytes bounds the read: a restore body is a file the client chose, and
// the whole point of reading it into memory is to inspect its keys. 64 MiB is far
// past any real account's authored configuration and far short of a problem.
const maxBackupBytes = 64 << 20

// knownBackupSections is every top-level key this build understands, so anything
// else in the file can be reported instead of ignored.
var knownBackupSections = map[string]bool{
	"version": true, "exported_at": true,
	"portfolios": true, "watchlists": true, "alerts": true, "trades": true,
	"report_templates": true, "schedules": true,
}

// unknownBackupSections names the keys present in the file that this build has no
// position on, sorted so the report is stable.
func unknownBackupSections(raw []byte) []string {
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(raw, &sections); err != nil {
		// Already reported by the typed decode; nothing to add here.
		return nil
	}
	var unknown []string
	for key, value := range sections {
		if knownBackupSections[key] {
			continue
		}
		// An empty or null section is not something the file was carrying, so
		// naming it would be noise about nothing.
		if len(value) == 0 || string(value) == "null" || string(value) == "[]" || string(value) == "{}" {
			continue
		}
		unknown = append(unknown, key)
	}
	sort.Strings(unknown)
	return unknown
}
