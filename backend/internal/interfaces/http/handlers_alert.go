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

type AlertUseCase interface {
	CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error)
	GetRule(ctx context.Context, userID, id string) (domain.AlertRule, error)
	ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
	UpdateRule(ctx context.Context, userID, id string, rule domain.AlertRule) error
	DeleteRule(ctx context.Context, userID, id string) error
	TestRule(ctx context.Context, userID, id string) (application.TestResult, error)
	ListEvents(ctx context.Context, userID, portfolioID, severity string, limit int) ([]domain.AlertEvent, error)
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
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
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
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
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
	severity := c.Query("severity")
	if severity != "" && !domain.AlertSeverity(severity).Valid() {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid severity")
		return
	}
	events, err := h.alerts.ListEvents(c.Request.Context(), currentUserID(c), c.Query("portfolio_id"), severity, limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, events)
}

func writeAlertError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrAlertNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidAlert):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}
