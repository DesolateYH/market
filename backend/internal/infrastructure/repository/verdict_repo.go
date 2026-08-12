package repository

import (
	"context"
	"fmt"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type VerdictRepository struct {
	db *sqlx.DB
}

func NewVerdictRepository(conn *sqlx.DB) *VerdictRepository {
	return &VerdictRepository{db: conn}
}

// ReplaceForRun writes one run's verdicts, replacing anything written for it
// before.
//
// Replace rather than append: a retried analysis produces a second, complete
// set of judgements for the same run, and keeping both would let one holding
// vote twice in the scorecard. The delete and the inserts share a transaction so
// a failure halfway cannot leave the run with a partial set — half a set still
// renders as a full one.
func (r *VerdictRepository) ReplaceForRun(ctx context.Context, userID, runID string, verdicts []domain.Verdict) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("verdict replace: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM analysis_verdict WHERE run_id = ? AND user_id = ?`, runID, userID); err != nil {
		return fmt.Errorf("verdict replace: clear: %w", err)
	}
	for _, verdict := range verdicts {
		id := verdict.ID
		if id == "" {
			id = uuid.NewString()
		}
		createdAt := verdict.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now().UTC()
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO analysis_verdict
				(id, user_id, run_id, code, name, action, confidence, horizon_days,
				 key_assumption, rationale, nav_at_verdict, verdict_date, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, userID, runID, verdict.Code, verdict.Name, string(verdict.Action),
			verdict.Confidence, verdict.HorizonDays, verdict.KeyAssumption, verdict.Rationale,
			verdict.NavAtVerdict, verdict.VerdictDate, createdAt.Unix()); err != nil {
			return fmt.Errorf("verdict replace: insert %s: %w", verdict.Code, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("verdict replace: commit: %w", err)
	}
	return nil
}

type verdictRow struct {
	ID            string  `db:"id"`
	RunID         string  `db:"run_id"`
	Code          string  `db:"code"`
	Name          string  `db:"name"`
	Action        string  `db:"action"`
	Confidence    int     `db:"confidence"`
	HorizonDays   int     `db:"horizon_days"`
	KeyAssumption string  `db:"key_assumption"`
	Rationale     string  `db:"rationale"`
	NavAtVerdict  float64 `db:"nav_at_verdict"`
	VerdictDate   string  `db:"verdict_date"`
	CreatedAt     int64   `db:"created_at"`
}

func (row verdictRow) toDomain() domain.Verdict {
	return domain.Verdict{
		ID: row.ID, RunID: row.RunID, Code: row.Code, Name: row.Name,
		Action: domain.VerdictAction(row.Action), Confidence: row.Confidence,
		HorizonDays: row.HorizonDays, KeyAssumption: row.KeyAssumption, Rationale: row.Rationale,
		NavAtVerdict: row.NavAtVerdict, VerdictDate: row.VerdictDate,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
	}
}

const verdictColumns = `id, run_id, code, name, action, confidence, horizon_days,
	key_assumption, rationale, nav_at_verdict, verdict_date, created_at`

// ListByRun returns one analysis's verdicts.
func (r *VerdictRepository) ListByRun(ctx context.Context, userID, runID string) ([]domain.Verdict, error) {
	var rows []verdictRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT `+verdictColumns+`
		FROM analysis_verdict
		WHERE run_id = ? AND user_id = ?
		ORDER BY code ASC`, runID, userID); err != nil {
		return nil, fmt.Errorf("verdict list by run: %w", err)
	}
	return toVerdicts(rows), nil
}

// ListSince returns every verdict made on or after the cutoff, newest first.
// This is what the scorecard scans.
func (r *VerdictRepository) ListSince(ctx context.Context, userID string, since time.Time, limit int) ([]domain.Verdict, error) {
	if limit <= 0 {
		limit = 1000
	}
	var rows []verdictRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT `+verdictColumns+`
		FROM analysis_verdict
		WHERE user_id = ? AND created_at >= ?
		ORDER BY created_at DESC
		LIMIT ?`, userID, since.Unix(), limit); err != nil {
		return nil, fmt.Errorf("verdict list since: %w", err)
	}
	return toVerdicts(rows), nil
}

// ListByCode returns one asset's judgement history, newest first — the timeline
// on the asset detail page.
func (r *VerdictRepository) ListByCode(ctx context.Context, userID, code string, limit int) ([]domain.Verdict, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []verdictRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT `+verdictColumns+`
		FROM analysis_verdict
		WHERE user_id = ? AND code = ?
		ORDER BY created_at DESC
		LIMIT ?`, userID, domain.NormalizeCode(code), limit); err != nil {
		return nil, fmt.Errorf("verdict list by code: %w", err)
	}
	return toVerdicts(rows), nil
}

func toVerdicts(rows []verdictRow) []domain.Verdict {
	out := make([]domain.Verdict, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out
}

// VerdictOutcomeRow is one settled verdict, as stored.
type VerdictOutcomeRow struct {
	VerdictID      string
	UserID         string
	EntryTradeDate string
	EntryNav       float64
	EvalTradeDate  string
	EvalNav        float64
	ReturnPct      float64
	// Correct is nil for an exactly-flat move: neither right nor wrong, and it
	// stays out of both halves of the accuracy ratio.
	Correct    *bool
	ComputedAt time.Time
}

// UpsertOutcome writes one settlement, correcting an earlier one for the same
// verdict rather than adding a row.
func (r *VerdictRepository) UpsertOutcome(ctx context.Context, outcome VerdictOutcomeRow) error {
	var correct *int64
	if outcome.Correct != nil {
		value := int64(0)
		if *outcome.Correct {
			value = 1
		}
		correct = &value
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO analysis_verdict_outcome
			(verdict_id, user_id, entry_trade_date, entry_nav, eval_trade_date,
			 eval_nav, return_pct, correct, computed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(verdict_id) DO UPDATE SET
			entry_trade_date = excluded.entry_trade_date,
			entry_nav = excluded.entry_nav,
			eval_trade_date = excluded.eval_trade_date,
			eval_nav = excluded.eval_nav,
			return_pct = excluded.return_pct,
			correct = excluded.correct,
			computed_at = excluded.computed_at`,
		outcome.VerdictID, outcome.UserID, outcome.EntryTradeDate, outcome.EntryNav,
		outcome.EvalTradeDate, outcome.EvalNav, outcome.ReturnPct, correct,
		outcome.ComputedAt.Unix()); err != nil {
		return fmt.Errorf("verdict outcome upsert: %w", err)
	}
	return nil
}

// ListOutcomes returns the settlements for the given verdict ids.
func (r *VerdictRepository) ListOutcomes(ctx context.Context, userID string, verdictIDs []string) (map[string]VerdictOutcomeRow, error) {
	out := map[string]VerdictOutcomeRow{}
	if len(verdictIDs) == 0 {
		return out, nil
	}
	query, args, err := sqlx.In(`
		SELECT verdict_id, entry_trade_date, entry_nav, eval_trade_date, eval_nav,
		       return_pct, correct, computed_at
		FROM analysis_verdict_outcome
		WHERE user_id = ? AND verdict_id IN (?)`, userID, verdictIDs)
	if err != nil {
		return nil, fmt.Errorf("verdict outcome list: build: %w", err)
	}
	type row struct {
		VerdictID      string  `db:"verdict_id"`
		EntryTradeDate string  `db:"entry_trade_date"`
		EntryNav       float64 `db:"entry_nav"`
		EvalTradeDate  string  `db:"eval_trade_date"`
		EvalNav        float64 `db:"eval_nav"`
		ReturnPct      float64 `db:"return_pct"`
		Correct        *int64  `db:"correct"`
		ComputedAt     int64   `db:"computed_at"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("verdict outcome list: %w", err)
	}
	for _, item := range rows {
		var correct *bool
		if item.Correct != nil {
			value := *item.Correct == 1
			correct = &value
		}
		out[item.VerdictID] = VerdictOutcomeRow{
			VerdictID: item.VerdictID, UserID: userID,
			EntryTradeDate: item.EntryTradeDate, EntryNav: item.EntryNav,
			EvalTradeDate: item.EvalTradeDate, EvalNav: item.EvalNav,
			ReturnPct: item.ReturnPct, Correct: correct,
			ComputedAt: time.Unix(item.ComputedAt, 0).UTC(),
		}
	}
	return out, nil
}
