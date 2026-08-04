package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type IndustryRunRepository struct {
	db *sqlx.DB
}

func NewIndustryRunRepository(conn *sqlx.DB) *IndustryRunRepository {
	return &IndustryRunRepository{db: conn}
}

const industryRunColumns = `industry_recommendation_run_id, industry_key, industry_label, status, report_md, warnings_json, created_at, completed_at, error_message`

type IndustryRunSummary struct {
	ID            string                   `json:"id"`
	IndustryKey   string                   `json:"industry_key"`
	IndustryLabel string                   `json:"industry_label"`
	Status        domain.IndustryRunStatus `json:"status"`
	PicksCount    int                      `json:"picks_count"`
	WarningsCount int                      `json:"warnings_count"`
	CreatedAt     time.Time                `json:"created_at"`
	CompletedAt   *time.Time               `json:"completed_at,omitempty"`
	ErrorMessage  string                   `json:"error_message"`
}

func (r *IndustryRunRepository) Create(ctx context.Context, userID string, industry domain.Industry) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO industry_recommendation_run
		  (industry_recommendation_run_id, user_id, industry_key, industry_label, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, industry.Key, industry.Label, string(domain.IndustryRunRunning), now); err != nil {
		return "", fmt.Errorf("industry run create: %w", err)
	}
	return id, nil
}

func (r *IndustryRunRepository) Complete(ctx context.Context, id string, run domain.IndustryFundRun) error {
	warnings, _ := json.Marshal(orEmptySlice(run.Warnings))
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("industry run complete: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE industry_recommendation_run
		SET status = ?, report_md = ?, warnings_json = ?, completed_at = ?, error_message = ''
		WHERE industry_recommendation_run_id = ?`,
		string(domain.IndustryRunCompleted), run.Report, string(warnings), now, id)
	if err != nil {
		return fmt.Errorf("industry run complete: update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := replaceIndustryPicks(ctx, tx, id, run.Picks); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *IndustryRunRepository) Fail(ctx context.Context, id, message string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE industry_recommendation_run SET status = ?, completed_at = ?, error_message = ? WHERE industry_recommendation_run_id = ?`,
		string(domain.IndustryRunFailed), now, message, id)
	if err != nil {
		return fmt.Errorf("industry run fail: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *IndustryRunRepository) Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error) {
	var row industryRunRow
	err := r.db.GetContext(ctx, &row,
		`SELECT `+industryRunColumns+` FROM industry_recommendation_run WHERE industry_recommendation_run_id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.IndustryFundRun{}, ErrNotFound
	}
	if err != nil {
		return domain.IndustryFundRun{}, fmt.Errorf("industry run get: %w", err)
	}
	run := rowToIndustryRun(row)
	picks, err := r.picksFor(ctx, id)
	if err != nil {
		return domain.IndustryFundRun{}, err
	}
	run.Picks = picks
	return run, nil
}

func (r *IndustryRunRepository) ListRecent(ctx context.Context, userID string, limit int) ([]IndustryRunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []industryRunRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT `+industryRunColumns+` FROM industry_recommendation_run WHERE user_id = ? ORDER BY created_at DESC LIMIT ?`, userID, limit); err != nil {
		return nil, fmt.Errorf("industry run list: %w", err)
	}
	out := make([]IndustryRunSummary, 0, len(rows))
	for _, row := range rows {
		run := rowToIndustryRun(row)
		picksCount := 0
		_ = r.db.GetContext(ctx, &picksCount, `SELECT COUNT(*) FROM industry_recommendation_pick WHERE industry_recommendation_run_id = ?`, run.ID)
		out = append(out, IndustryRunSummary{
			ID: run.ID, IndustryKey: run.IndustryKey, IndustryLabel: run.IndustryLabel, Status: run.Status,
			PicksCount: picksCount, WarningsCount: len(run.Warnings), CreatedAt: run.CreatedAt,
			CompletedAt: run.CompletedAt, ErrorMessage: run.ErrorMessage,
		})
	}
	return out, nil
}

type industryRunRow struct {
	ID            string        `db:"industry_recommendation_run_id"`
	IndustryKey   string        `db:"industry_key"`
	IndustryLabel string        `db:"industry_label"`
	Status        string        `db:"status"`
	ReportMD      string        `db:"report_md"`
	WarningsJSON  string        `db:"warnings_json"`
	CreatedAt     int64         `db:"created_at"`
	CompletedAt   sql.NullInt64 `db:"completed_at"`
	ErrorMessage  string        `db:"error_message"`
}

func rowToIndustryRun(row industryRunRow) domain.IndustryFundRun {
	run := domain.IndustryFundRun{
		ID: row.ID, IndustryKey: row.IndustryKey, IndustryLabel: row.IndustryLabel,
		Status: domain.IndustryRunStatus(row.Status), Report: row.ReportMD,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	_ = json.Unmarshal([]byte(row.WarningsJSON), &run.Warnings)
	return run
}

func replaceIndustryPicks(ctx context.Context, tx *sqlx.Tx, runID string, picks []domain.IndustryFundPick) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM industry_recommendation_pick WHERE industry_recommendation_run_id = ?`, runID); err != nil {
		return fmt.Errorf("industry picks clear: %w", err)
	}
	for i, p := range picks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO industry_recommendation_pick
			  (industry_recommendation_run_id, code, name, fund_type, return_1m, return_3m, return_6m, return_1y,
			   manager, manager_star, rank_in_category, category_total, scale_yi, score, reason, risk_note, position,
			   position_note, drawdown_from_recent_high_pct, entry_nav, entry_nav_date)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, p.Code, p.Name, p.FundType, p.Return1M, p.Return3M, p.Return6M, p.Return1Y,
			p.Manager, p.ManagerStar, p.RankInCategory, p.CategoryTotal, p.ScaleYi, p.Score, p.Reason, p.RiskNote, i,
			p.PositionNote, p.DrawdownFromRecentHighPct, p.EntryNav, nullableText(p.EntryNavDate)); err != nil {
			return fmt.Errorf("industry pick insert: %w", err)
		}
	}
	return nil
}

func (r *IndustryRunRepository) picksFor(ctx context.Context, runID string) ([]domain.IndustryFundPick, error) {
	type row struct {
		Code           string   `db:"code"`
		Name           string   `db:"name"`
		FundType       string   `db:"fund_type"`
		Return1M       float64  `db:"return_1m"`
		Return3M       float64  `db:"return_3m"`
		Return6M       float64  `db:"return_6m"`
		Return1Y       float64  `db:"return_1y"`
		Manager        string   `db:"manager"`
		ManagerStar    int      `db:"manager_star"`
		RankInCategory int      `db:"rank_in_category"`
		CategoryTotal  int      `db:"category_total"`
		ScaleYi        float64  `db:"scale_yi"`
		Score          float64  `db:"score"`
		Reason         string   `db:"reason"`
		RiskNote       string   `db:"risk_note"`
		Position       int      `db:"position"`
		PositionNote   string   `db:"position_note"`
		DrawdownPct    *float64 `db:"drawdown_from_recent_high_pct"`
		EntryNav       *float64 `db:"entry_nav"`
		EntryNavDate   *string  `db:"entry_nav_date"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT code, name, fund_type, return_1m, return_3m, return_6m, return_1y,
		       manager, manager_star, rank_in_category, category_total, scale_yi, score, reason, risk_note, position,
		       position_note, drawdown_from_recent_high_pct, entry_nav, entry_nav_date
		FROM industry_recommendation_pick WHERE industry_recommendation_run_id = ? ORDER BY position`, runID); err != nil {
		return nil, fmt.Errorf("industry picks: %w", err)
	}
	out := make([]domain.IndustryFundPick, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.IndustryFundPick{
			Code: row.Code, Name: row.Name, FundType: row.FundType,
			Return1M: row.Return1M, Return3M: row.Return3M, Return6M: row.Return6M, Return1Y: row.Return1Y,
			Manager: row.Manager, ManagerStar: row.ManagerStar, RankInCategory: row.RankInCategory,
			CategoryTotal: row.CategoryTotal, ScaleYi: row.ScaleYi, Score: row.Score,
			Reason: row.Reason, RiskNote: row.RiskNote, Position: row.Position,
			PositionNote: row.PositionNote, DrawdownFromRecentHighPct: row.DrawdownPct,
			EntryNav: row.EntryNav, EntryNavDate: orEmptyText(row.EntryNavDate),
		})
	}
	return out, nil
}

// nullableText keeps an unknown trading day out of the row as NULL rather than
// as "": a WHERE entry_nav_date IS NOT NULL has to mean what it says.
func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func orEmptyText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
