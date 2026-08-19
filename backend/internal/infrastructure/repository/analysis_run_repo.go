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
	"strings"
)

type AnalysisRunRepository struct {
	db *sqlx.DB
}

func NewAnalysisRunRepository(conn *sqlx.DB) *AnalysisRunRepository {
	return &AnalysisRunRepository{db: conn}
}

// RunSummary is the list projection (no heavy JSON bodies).
type RunSummary struct {
	ID            string                   `json:"id"`
	PortfolioID   string                   `json:"portfolio_id"`
	TriggeredBy   domain.TriggeredBy       `json:"triggered_by"`
	Status        domain.AnalysisRunStatus `json:"status"`
	StartedAt     time.Time                `json:"started_at"`
	CompletedAt   *time.Time               `json:"completed_at,omitempty"`
	HoldingsCount int                      `json:"holdings_count"`
	// HoldingLabels names the first few positions the run covered, so a list of
	// runs says what each one was about rather than only how many rows it had.
	// Name where the holding carried one, code otherwise — never a blank.
	HoldingLabels []string `json:"holding_labels,omitempty"`
	WarningsCount int      `json:"warnings_count"`
	ErrorMessage  string   `json:"error_message"`
}

// summaryLabelCap is how many positions a summary names. Enough to recognise a run,
// short enough to stay on one line beside the date; HoldingsCount carries the rest.
const summaryLabelCap = 4

// Create inserts a new run in the "running" state and returns its id.
func (r *AnalysisRunRepository) Create(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO analysis_run (id, user_id, portfolio_id, triggered_by, status, started_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, portfolioID, string(trigger), string(domain.RunStatusRunning), now,
	); err != nil {
		return "", fmt.Errorf("analysis run create: %w", err)
	}
	return id, nil
}

// CreateQuick inserts a portfolio-less run (quick analysis) in the "running"
// state. portfolio_id is NULL, which SQLite exempts from FK enforcement.
func (r *AnalysisRunRepository) CreateQuick(ctx context.Context, userID string, trigger domain.TriggeredBy) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO analysis_run (id, user_id, portfolio_id, triggered_by, status, started_at) VALUES (?, ?, NULL, ?, ?, ?)`,
		id, userID, string(trigger), string(domain.RunStatusRunning), now,
	); err != nil {
		return "", fmt.Errorf("analysis run create quick: %w", err)
	}
	return id, nil
}

// Complete fills in the result columns and marks the run completed.
func (r *AnalysisRunRepository) Complete(ctx context.Context, id string, result domain.AnalysisRun) error {
	holdings, _ := json.Marshal(result.Holdings)
	summary, _ := json.Marshal(result.Summary)
	warnings, _ := json.Marshal(orEmptySlice(result.Warnings))
	sourceResults, _ := json.Marshal(orEmptySourceResults(result.SourceResults))
	dataSources, _ := json.Marshal(orEmptySlice(result.DataSources))
	sourceConfig, _ := json.Marshal(result.SourceConfig)
	bull, bear := "", ""
	if result.Debate != nil {
		bull, bear = result.Debate.Bull, result.Debate.Bear
	}
	now := time.Now().Unix()

	res, err := r.db.ExecContext(ctx, `
		UPDATE analysis_run SET
			status = ?, completed_at = ?, source_config_json = ?, holdings_json = ?,
			summary_json = ?, report_md = ?, warnings_json = ?, source_results_json = ?, data_sources_json = ?,
			mode = ?, debate_bull = ?, debate_bear = ?
		WHERE id = ?`,
		string(domain.RunStatusCompleted), now, string(sourceConfig), string(holdings),
		string(summary), result.Report, string(warnings), string(sourceResults), string(dataSources),
		string(result.Mode.Normalized()), bull, bear,
		id,
	)
	if err != nil {
		return fmt.Errorf("analysis run complete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AnalysisRunRepository) Fail(ctx context.Context, id string, message string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE analysis_run SET status = ?, completed_at = ?, error_message = ? WHERE id = ?`,
		string(domain.RunStatusFailed), now, message, id)
	if err != nil {
		return fmt.Errorf("analysis run fail: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

type runRow struct {
	ID                string         `db:"id"`
	PortfolioID       sql.NullString `db:"portfolio_id"`
	TriggeredBy       string         `db:"triggered_by"`
	Status            string         `db:"status"`
	StartedAt         int64          `db:"started_at"`
	CompletedAt       sql.NullInt64  `db:"completed_at"`
	SourceConfigJSON  string         `db:"source_config_json"`
	HoldingsJSON      string         `db:"holdings_json"`
	SummaryJSON       string         `db:"summary_json"`
	ReportMD          string         `db:"report_md"`
	WarningsJSON      string         `db:"warnings_json"`
	SourceResultsJSON string         `db:"source_results_json"`
	DataSourcesJSON   string         `db:"data_sources_json"`
	ErrorMessage      string         `db:"error_message"`
	Mode              string         `db:"mode"`
	DebateBull        string         `db:"debate_bull"`
	DebateBear        string         `db:"debate_bear"`
}

func (r *AnalysisRunRepository) Get(ctx context.Context, userID, id string) (domain.AnalysisRun, error) {
	var row runRow
	err := r.db.GetContext(ctx, &row, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message,
		       mode, debate_bull, debate_bear
		FROM analysis_run WHERE id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AnalysisRun{}, ErrNotFound
	}
	if err != nil {
		return domain.AnalysisRun{}, fmt.Errorf("analysis run get: %w", err)
	}
	return rowToRun(row), nil
}

func (r *AnalysisRunRepository) ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]RunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []runRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message
		FROM analysis_run WHERE portfolio_id = ? AND user_id = ? ORDER BY started_at DESC LIMIT ?`, portfolioID, userID, limit); err != nil {
		return nil, fmt.Errorf("analysis run list: %w", err)
	}
	return rowsToSummaries(rows), nil
}

// ListQuick returns the user's portfolio-less runs (quick analyses), newest first.
func (r *AnalysisRunRepository) ListQuick(ctx context.Context, userID string, limit int) ([]RunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []runRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message
		FROM analysis_run WHERE user_id = ? AND portfolio_id IS NULL
		ORDER BY started_at DESC LIMIT ?`, userID, limit); err != nil {
		return nil, fmt.Errorf("analysis run list quick: %w", err)
	}
	return rowsToSummaries(rows), nil
}

// holdingLabels is the first few holdings, named as a human would recognise them.
func holdingLabels(holdings []domain.AnalyzedHolding) []string {
	if len(holdings) == 0 {
		return nil
	}
	labels := make([]string, 0, min(len(holdings), summaryLabelCap))
	for _, holding := range holdings {
		if len(labels) == summaryLabelCap {
			break
		}
		label := strings.TrimSpace(holding.Quote.Name)
		if label == "" {
			label = holding.Code
		}
		if label != "" {
			labels = append(labels, label)
		}
	}
	return labels
}

func rowsToSummaries(rows []runRow) []RunSummary {
	out := make([]RunSummary, 0, len(rows))
	for _, row := range rows {
		run := rowToRun(row)
		out = append(out, RunSummary{
			ID:            run.ID,
			PortfolioID:   run.PortfolioID,
			TriggeredBy:   run.TriggeredBy,
			Status:        run.Status,
			StartedAt:     run.StartedAt,
			CompletedAt:   run.CompletedAt,
			HoldingsCount: len(run.Holdings),
			HoldingLabels: holdingLabels(run.Holdings),
			WarningsCount: len(run.Warnings),
			ErrorMessage:  run.ErrorMessage,
		})
	}
	return out
}

// CountSince counts the user's runs started at or after the given unix time,
// across every portfolio plus portfolio-less quick analyses.
func (r *AnalysisRunRepository) CountSince(ctx context.Context, userID string, sinceUnix int64) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(*) FROM analysis_run WHERE user_id = ? AND started_at >= ?`, userID, sinceUnix); err != nil {
		return 0, fmt.Errorf("analysis run count since: %w", err)
	}
	return n, nil
}

func (r *AnalysisRunRepository) Delete(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM analysis_run WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("analysis run delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToRun(row runRow) domain.AnalysisRun {
	run := domain.AnalysisRun{
		ID:           row.ID,
		PortfolioID:  row.PortfolioID.String,
		TriggeredBy:  domain.TriggeredBy(row.TriggeredBy),
		Status:       domain.AnalysisRunStatus(row.Status),
		StartedAt:    time.Unix(row.StartedAt, 0).UTC(),
		Report:       row.ReportMD,
		ErrorMessage: row.ErrorMessage,
		Mode:         domain.AnalysisMode(row.Mode).Normalized(),
	}
	// Only attach a transcript when there is one: an empty struct would render
	// as a debate panel with two blank sides.
	if row.DebateBull != "" || row.DebateBear != "" {
		run.Debate = &domain.DebateTranscript{Bull: row.DebateBull, Bear: row.DebateBear}
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	_ = json.Unmarshal([]byte(row.SourceConfigJSON), &run.SourceConfig)
	_ = json.Unmarshal([]byte(row.HoldingsJSON), &run.Holdings)
	_ = json.Unmarshal([]byte(row.SummaryJSON), &run.Summary)
	_ = json.Unmarshal([]byte(row.WarningsJSON), &run.Warnings)
	_ = json.Unmarshal([]byte(row.SourceResultsJSON), &run.SourceResults)
	_ = json.Unmarshal([]byte(row.DataSourcesJSON), &run.DataSources)
	return run
}

func orEmptySlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orEmptySourceResults(s []domain.SourceResult) []domain.SourceResult {
	if s == nil {
		return []domain.SourceResult{}
	}
	return s
}

// HoldingsSnapshot is one completed run's holdings at a point in time (for performance).
type HoldingsSnapshot struct {
	StartedAt time.Time
	Holdings  []domain.AnalyzedHolding
}

// GetLatestCompleted returns the most recent completed run for a portfolio.
// ok=false when the portfolio has no completed run yet.
func (r *AnalysisRunRepository) GetLatestCompleted(ctx context.Context, userID, portfolioID string) (domain.AnalysisRun, bool, error) {
	var row runRow
	err := r.db.GetContext(ctx, &row, `
		SELECT id, portfolio_id, triggered_by, status, started_at, completed_at,
		       source_config_json, holdings_json, summary_json, report_md,
		       warnings_json, source_results_json, data_sources_json, error_message
		FROM analysis_run
		WHERE portfolio_id = ? AND user_id = ? AND status = ?
		ORDER BY started_at DESC, rowid DESC LIMIT 1`,
		portfolioID, userID, string(domain.RunStatusCompleted))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AnalysisRun{}, false, nil
	}
	if err != nil {
		return domain.AnalysisRun{}, false, fmt.Errorf("analysis run latest completed: %w", err)
	}
	return rowToRun(row), true, nil
}

// ListCompletedHoldings returns completed runs' holdings ordered by started_at ASC.
// sinceUnix=0 means all history.
func (r *AnalysisRunRepository) ListCompletedHoldings(ctx context.Context, userID, portfolioID string, sinceUnix int64) ([]HoldingsSnapshot, error) {
	type row struct {
		StartedAt    int64  `db:"started_at"`
		HoldingsJSON string `db:"holdings_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT started_at, holdings_json FROM analysis_run
		WHERE portfolio_id = ? AND user_id = ? AND status = ? AND started_at >= ?
		ORDER BY started_at ASC`,
		portfolioID, userID, string(domain.RunStatusCompleted), sinceUnix); err != nil {
		return nil, fmt.Errorf("analysis run list completed holdings: %w", err)
	}
	out := make([]HoldingsSnapshot, 0, len(rows))
	for _, row := range rows {
		var holdings []domain.AnalyzedHolding
		_ = json.Unmarshal([]byte(row.HoldingsJSON), &holdings)
		out = append(out, HoldingsSnapshot{StartedAt: time.Unix(row.StartedAt, 0).UTC(), Holdings: holdings})
	}
	return out, nil
}
