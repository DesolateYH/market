package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type AlertRepository struct {
	db *sqlx.DB
}

func NewAlertRepository(conn *sqlx.DB) *AlertRepository {
	return &AlertRepository{db: conn}
}

func (r *AlertRepository) CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	channels, _ := json.Marshal(orEmptySlice(rule.Channels))
	severity := rule.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO alert_rule (id, user_id, portfolio_id, name, metric, comparator, threshold, code, severity, channels_json, cooldown_minutes, quiet_from, quiet_to, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, rule.PortfolioID, rule.Name, string(rule.Metric), string(rule.Comparator), rule.Threshold,
		rule.Code, string(severity), string(channels), rule.CooldownMinutes, rule.QuietFrom, rule.QuietTo, enabled, now, now,
	); err != nil {
		return "", fmt.Errorf("alert create rule: %w", err)
	}
	return id, nil
}

type alertRuleRow struct {
	ID              string        `db:"id"`
	PortfolioID     string        `db:"portfolio_id"`
	Name            string        `db:"name"`
	Metric          string        `db:"metric"`
	Comparator      string        `db:"comparator"`
	Threshold       float64       `db:"threshold"`
	Code            string        `db:"code"`
	Severity        string        `db:"severity"`
	ChannelsJSON    string        `db:"channels_json"`
	CooldownMinutes int           `db:"cooldown_minutes"`
	QuietFrom       string        `db:"quiet_from"`
	QuietTo         string        `db:"quiet_to"`
	Enabled         int           `db:"enabled"`
	LastTriggeredAt sql.NullInt64 `db:"last_triggered_at"`
	CreatedAt       int64         `db:"created_at"`
	UpdatedAt       int64         `db:"updated_at"`
}

const alertRuleCols = `id, portfolio_id, name, metric, comparator, threshold, code, severity, channels_json, cooldown_minutes, quiet_from, quiet_to, enabled, last_triggered_at, created_at, updated_at`

func (r *AlertRepository) GetRule(ctx context.Context, userID, id string) (domain.AlertRule, error) {
	var row alertRuleRow
	err := r.db.GetContext(ctx, &row, `SELECT `+alertRuleCols+` FROM alert_rule WHERE id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AlertRule{}, ErrNotFound
	}
	if err != nil {
		return domain.AlertRule{}, fmt.Errorf("alert get rule: %w", err)
	}
	return rowToAlertRule(row), nil
}

func (r *AlertRepository) ListRules(ctx context.Context, userID string) ([]domain.AlertRule, error) {
	return r.queryRules(ctx, `SELECT `+alertRuleCols+` FROM alert_rule WHERE user_id = ? ORDER BY created_at DESC`, userID)
}

func (r *AlertRepository) ListRulesByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error) {
	return r.queryRules(ctx, `SELECT `+alertRuleCols+` FROM alert_rule WHERE portfolio_id = ? AND user_id = ? ORDER BY created_at DESC`, portfolioID, userID)
}

func (r *AlertRepository) ListEnabledByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error) {
	return r.queryRules(ctx, `SELECT `+alertRuleCols+` FROM alert_rule WHERE portfolio_id = ? AND user_id = ? AND enabled = 1 ORDER BY created_at DESC`, portfolioID, userID)
}

func (r *AlertRepository) queryRules(ctx context.Context, sqlStr string, args ...any) ([]domain.AlertRule, error) {
	var rows []alertRuleRow
	if err := r.db.SelectContext(ctx, &rows, sqlStr, args...); err != nil {
		return nil, fmt.Errorf("alert list rules: %w", err)
	}
	out := make([]domain.AlertRule, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToAlertRule(row))
	}
	return out, nil
}

func (r *AlertRepository) UpdateRule(ctx context.Context, userID string, rule domain.AlertRule) error {
	now := time.Now().Unix()
	channels, _ := json.Marshal(orEmptySlice(rule.Channels))
	severity := rule.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE alert_rule SET portfolio_id = ?, name = ?, metric = ?, comparator = ?, threshold = ?, code = ?, severity = ?, channels_json = ?, cooldown_minutes = ?, quiet_from = ?, quiet_to = ?, enabled = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		rule.PortfolioID, rule.Name, string(rule.Metric), string(rule.Comparator), rule.Threshold, rule.Code,
		string(severity), string(channels), rule.CooldownMinutes, rule.QuietFrom, rule.QuietTo, enabled, now, rule.ID, userID,
	)
	if err != nil {
		return fmt.Errorf("alert update rule: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepository) MarkTriggered(ctx context.Context, userID, id string, firedAt int64) error {
	res, err := r.db.ExecContext(ctx, `UPDATE alert_rule SET last_triggered_at = ? WHERE id = ? AND user_id = ?`, firedAt, id, userID)
	if err != nil {
		return fmt.Errorf("alert mark triggered: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepository) DeleteRule(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM alert_rule WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("alert delete rule: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepository) CreateEvent(ctx context.Context, userID string, ev domain.AlertEvent) error {
	id := uuid.NewString()
	severity := ev.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO alert_event (id, user_id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, ev.RuleID, ev.RuleName, ev.PortfolioID, time.Now().Unix(), string(severity), ev.Message, ev.ObservedValue, ev.Threshold,
	); err != nil {
		return fmt.Errorf("alert create event: %w", err)
	}
	return nil
}

func (r *AlertRepository) ListEventsByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]domain.AlertEvent, error) {
	return r.listEvents(ctx,
		`SELECT id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold
		 FROM alert_event WHERE portfolio_id = ? AND user_id = ? ORDER BY fired_at DESC, rowid DESC LIMIT ?`,
		portfolioID, userID, normalizeEventLimit(limit))
}

// ListEventsByRule is one rule's firing history, newest first.
//
// Served by idx_alert_event_rule_fired. Scoped by user_id as well as rule_id: the
// rule may since have been deleted, so its id alone is no longer a claim about who
// owns the events it left behind.
func (r *AlertRepository) ListEventsByRule(ctx context.Context, userID, ruleID string, limit int) ([]domain.AlertEvent, error) {
	return r.listEvents(ctx,
		`SELECT id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold
		 FROM alert_event WHERE rule_id = ? AND user_id = ? ORDER BY fired_at DESC, rowid DESC LIMIT ?`,
		ruleID, userID, normalizeEventLimit(limit))
}

func (r *AlertRepository) ListEvents(ctx context.Context, userID, severity string, limit int) ([]domain.AlertEvent, error) {
	if severity != "" {
		return r.listEvents(ctx,
			`SELECT id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold
			 FROM alert_event WHERE user_id = ? AND severity = ? ORDER BY fired_at DESC, rowid DESC LIMIT ?`,
			userID, severity, normalizeEventLimit(limit))
	}
	return r.listEvents(ctx,
		`SELECT id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold
		 FROM alert_event WHERE user_id = ? ORDER BY fired_at DESC, rowid DESC LIMIT ?`,
		userID, normalizeEventLimit(limit))
}

// CountEventsByRuleSince counts each rule's firings inside the last `days`.
//
// One grouped query for the whole page rather than one per rule, served by
// idx_alert_event_rule_fired. Rules that did not fire are simply absent from the
// map — the caller turns that into a real 0, which is the point of the number.
func (r *AlertRepository) CountEventsByRuleSince(ctx context.Context, userID string, days int) (map[string]int, error) {
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days).Unix()
	type countRow struct {
		RuleID string `db:"rule_id"`
		N      int    `db:"n"`
	}
	var rows []countRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT rule_id, COUNT(*) AS n FROM alert_event
		WHERE user_id = ? AND fired_at >= ? GROUP BY rule_id`, userID, since); err != nil {
		return nil, fmt.Errorf("alert count events by rule: %w", err)
	}
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.RuleID] = row.N
	}
	return out, nil
}

func normalizeEventLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	return limit
}

func (r *AlertRepository) listEvents(ctx context.Context, query string, args ...any) ([]domain.AlertEvent, error) {
	type eventRow struct {
		ID            string  `db:"id"`
		RuleID        string  `db:"rule_id"`
		RuleName      string  `db:"rule_name"`
		PortfolioID   string  `db:"portfolio_id"`
		FiredAt       int64   `db:"fired_at"`
		Severity      string  `db:"severity"`
		Message       string  `db:"message"`
		ObservedValue float64 `db:"observed_value"`
		Threshold     float64 `db:"threshold"`
	}
	var rows []eventRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("alert list events: %w", err)
	}
	out := make([]domain.AlertEvent, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.AlertEvent{
			ID: row.ID, RuleID: row.RuleID, RuleName: row.RuleName, PortfolioID: row.PortfolioID,
			FiredAt: time.Unix(row.FiredAt, 0).UTC(), Severity: domain.AlertSeverity(row.Severity),
			Message: row.Message, ObservedValue: row.ObservedValue, Threshold: row.Threshold,
		})
	}
	return out, nil
}

func rowToAlertRule(row alertRuleRow) domain.AlertRule {
	rule := domain.AlertRule{
		ID: row.ID, PortfolioID: row.PortfolioID, Name: row.Name,
		Metric: domain.AlertMetric(row.Metric), Comparator: domain.Comparator(row.Comparator),
		Threshold: row.Threshold, Code: row.Code, Severity: domain.AlertSeverity(row.Severity),
		CooldownMinutes: row.CooldownMinutes, QuietFrom: row.QuietFrom, QuietTo: row.QuietTo,
		Enabled:   row.Enabled == 1,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
	_ = json.Unmarshal([]byte(row.ChannelsJSON), &rule.Channels)
	if rule.Channels == nil {
		rule.Channels = []string{}
	}
	if row.LastTriggeredAt.Valid {
		t := time.Unix(row.LastTriggeredAt.Int64, 0).UTC()
		rule.LastTriggeredAt = &t
	}
	return rule
}
