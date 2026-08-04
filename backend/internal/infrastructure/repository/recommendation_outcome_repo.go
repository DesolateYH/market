package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// RecommendationOutcome is one pick's realized return over one horizon, as
// stored. It lives here rather than on the pick row because replaceIndustryPicks
// rewrites every pick on each Complete and would take it with it.
type RecommendationOutcome struct {
	ID     string
	UserID string
	RunID  string
	Code   string
	// HorizonDays is part of the identity: the same pick at 30 and at 90 trading
	// days are two measurements, not one that replaces the other.
	HorizonDays    int
	EntryTradeDate string
	EntryNav       float64
	EvalTradeDate  string
	EvalNav        float64
	ReturnPct      float64
	ComputedAt     time.Time
}

type RecommendationOutcomeRepository struct {
	db *sqlx.DB
}

func NewRecommendationOutcomeRepository(conn *sqlx.DB) *RecommendationOutcomeRepository {
	return &RecommendationOutcomeRepository{db: conn}
}

// Upsert writes one measurement, correcting any earlier write of the same
// (run, code, horizon) rather than adding a row — a backtest is recomputed on
// every read, and duplicated rows would inflate the sample the average is over.
func (r *RecommendationOutcomeRepository) Upsert(ctx context.Context, o RecommendationOutcome) error {
	id := o.ID
	if id == "" {
		id = uuid.NewString()
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO recommendation_outcome
			(id, user_id, run_id, code, horizon_days, entry_trade_date, entry_nav,
			 eval_trade_date, eval_nav, return_pct, computed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id, code, horizon_days) DO UPDATE SET
			entry_trade_date = excluded.entry_trade_date,
			entry_nav = excluded.entry_nav,
			eval_trade_date = excluded.eval_trade_date,
			eval_nav = excluded.eval_nav,
			return_pct = excluded.return_pct,
			computed_at = excluded.computed_at`,
		id, o.UserID, o.RunID, o.Code, o.HorizonDays, o.EntryTradeDate, o.EntryNav,
		o.EvalTradeDate, o.EvalNav, o.ReturnPct, o.ComputedAt.Unix()); err != nil {
		return fmt.Errorf("recommendation outcome upsert: %w", err)
	}
	return nil
}

// ListByRun returns one run's outcomes at one horizon, ordered by code so the
// list is stable between reads.
func (r *RecommendationOutcomeRepository) ListByRun(ctx context.Context, userID, runID string, horizonDays int) ([]RecommendationOutcome, error) {
	type row struct {
		ID             string  `db:"id"`
		Code           string  `db:"code"`
		HorizonDays    int     `db:"horizon_days"`
		EntryTradeDate string  `db:"entry_trade_date"`
		EntryNav       float64 `db:"entry_nav"`
		EvalTradeDate  string  `db:"eval_trade_date"`
		EvalNav        float64 `db:"eval_nav"`
		ReturnPct      float64 `db:"return_pct"`
		ComputedAt     int64   `db:"computed_at"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT id, code, horizon_days, entry_trade_date, entry_nav, eval_trade_date,
		       eval_nav, return_pct, computed_at
		FROM recommendation_outcome
		WHERE run_id = ? AND user_id = ? AND horizon_days = ?
		ORDER BY code ASC`,
		runID, userID, horizonDays); err != nil {
		return nil, fmt.Errorf("recommendation outcome list: %w", err)
	}
	out := make([]RecommendationOutcome, 0, len(rows))
	for _, row := range rows {
		out = append(out, RecommendationOutcome{
			ID: row.ID, UserID: userID, RunID: runID, Code: row.Code,
			HorizonDays: row.HorizonDays, EntryTradeDate: row.EntryTradeDate, EntryNav: row.EntryNav,
			EvalTradeDate: row.EvalTradeDate, EvalNav: row.EvalNav, ReturnPct: row.ReturnPct,
			ComputedAt: time.Unix(row.ComputedAt, 0).UTC(),
		})
	}
	return out, nil
}
