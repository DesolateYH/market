package httpapi

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type AlertUseCase interface {
	CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error)
	GetRule(ctx context.Context, userID, id string) (domain.AlertRule, error)
	ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
	UpdateRule(ctx context.Context, userID, id string, rule domain.AlertRule) error
	DeleteRule(ctx context.Context, userID, id string) error
	TestRule(ctx context.Context, userID, id string) (application.TestResult, error)
	ListEvents(ctx context.Context, userID string, f application.AlertEventFilter, limit int) ([]domain.AlertEvent, error)
	ExportEvents(ctx context.Context, userID string, f application.AlertEventFilter) ([]application.AlertEventExport, error)
}

type AlertHandler struct {
	alerts AlertUseCase
}

func NewAlertHandler(a AlertUseCase) AlertHandler { return AlertHandler{alerts: a} }

type alertPayload struct {
	PortfolioID     string   `json:"portfolio_id"`
	Name            string   `json:"name"`
	Metric          string   `json:"metric"`
	Comparator      string   `json:"comparator"`
	Threshold       float64  `json:"threshold"`
	Code            string   `json:"code"`
	Severity        string   `json:"severity"`
	Channels        []string `json:"channels"`
	CooldownMinutes int      `json:"cooldown_minutes"`
	QuietFrom       string   `json:"quiet_from"`
	QuietTo         string   `json:"quiet_to"`
	Enabled         bool     `json:"enabled"`
}

func (p alertPayload) toDomain() domain.AlertRule {
	return domain.AlertRule{
		PortfolioID: p.PortfolioID, Name: p.Name, Metric: domain.AlertMetric(p.Metric),
		Comparator: domain.Comparator(p.Comparator), Threshold: p.Threshold, Code: p.Code,
		Severity: domain.AlertSeverity(p.Severity), Channels: p.Channels,
		CooldownMinutes: p.CooldownMinutes, QuietFrom: p.QuietFrom, QuietTo: p.QuietTo,
		Enabled: p.Enabled,
	}
}

func (h AlertHandler) List(c *gin.Context) {
	rules, err := h.alerts.ListRules(c.Request.Context(), currentUserID(c), c.Query("portfolio_id"))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, rules)
}

func (h AlertHandler) Create(c *gin.Context) {
	var req alertPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	id, err := h.alerts.CreateRule(c.Request.Context(), currentUserID(c), req.toDomain())
	if err != nil {
		writeAlertError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h AlertHandler) Get(c *gin.Context) {
	rule, err := h.alerts.GetRule(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeAlertError(c, err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

func (h AlertHandler) Update(c *gin.Context) {
	var req alertPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	if err := h.alerts.UpdateRule(c.Request.Context(), currentUserID(c), c.Param("id"), req.toDomain()); err != nil {
		writeAlertError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h AlertHandler) Delete(c *gin.Context) {
	if err := h.alerts.DeleteRule(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeAlertError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h AlertHandler) Test(c *gin.Context) {
	res, err := h.alerts.TestRule(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeAlertError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h AlertHandler) ListEvents(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	filter, ok := alertEventFilter(c)
	if !ok {
		return
	}
	events, err := h.alerts.ListEvents(c.Request.Context(), currentUserID(c), filter, limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, events)
}

// alertEventFilter reads the shared query parameters for both the list and the
// export, so the download cannot end up honouring a different set of filters than
// the page it was started from.
func alertEventFilter(c *gin.Context) (application.AlertEventFilter, bool) {
	severity := c.Query("severity")
	if severity != "" && !domain.AlertSeverity(severity).Valid() {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "告警级别只能是 info 或 warning")
		return application.AlertEventFilter{}, false
	}
	return application.AlertEventFilter{
		PortfolioID: c.Query("portfolio_id"),
		RuleID:      c.Query("rule_id"),
		Severity:    severity,
	}, true
}

// ExportEventsCSV downloads the fired-event history behind the current filters.
//
// Every other data surface in the app can leave it — trades, performance,
// portfolios, reports — and the alert history could not, which is the one record
// of what the app actually told you and when. Capped at
// application.AlertExportCap rows, which the UI states beside the button.
func (h AlertHandler) ExportEventsCSV(c *gin.Context) {
	filter, ok := alertEventFilter(c)
	if !ok {
		return
	}
	rows, err := h.alerts.ExportEvents(c.Request.Context(), currentUserID(c), filter)
	if err != nil {
		writeInternalError(c, err)
		return
	}

	var b strings.Builder
	// Excel assumes the system codepage without a BOM, which garbles the names.
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"fired_at", "portfolio", "rule", "severity", "message", "observed_value", "threshold"})
	for _, row := range rows {
		_ = w.Write([]string{
			// Market time, so the timestamps line up with what the page showed
			// rather than shifting by hours in a western zone.
			row.Event.FiredAt.In(marketZone()).Format("2006-01-02 15:04:05"),
			// Blank where the thing is gone, rather than a name the export made up.
			csvSafeCell(row.PortfolioName),
			csvSafeCell(row.RuleName),
			string(row.Event.Severity),
			csvSafeCell(row.Event.Message),
			// Free-form numbers: a drawdown percent and a money threshold share
			// this column, so they keep the precision they were recorded with
			// rather than being rounded to a shape only one of them fits.
			strconv.FormatFloat(row.Event.ObservedValue, 'f', -1, 64),
			strconv.FormatFloat(row.Event.Threshold, 'f', -1, 64),
		})
	}
	w.Flush()

	c.Header("Content-Disposition", attachmentDisposition("alert-events.csv"))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(b.String()))
}

func writeAlertError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrAlertNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, application.ErrDuplicateAlertRule):
		// A conflict with something that already exists, not a malformed request:
		// the payload was fine and names the rule to go edit instead.
		writeError(c, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrInvalidAlert):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}
