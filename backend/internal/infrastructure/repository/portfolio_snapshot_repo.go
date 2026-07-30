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

// PortfolioSnapshot is one portfolio's market value on one trading day, recorded
// independently of analysis runs so the performance curve advances every day.
type PortfolioSnapshot struct {
	ID          string
	UserID      string
	PortfolioID string
	// TradeDate is the Shanghai calendar day, and the uniqueness key: a second
	// write on the same day corrects that day rather than adding a point.
	TradeDate  string
	ObservedAt time.Time
	TotalValue float64
	CashAmount float64
	Holdings   []domain.AnalyzedHolding
}

type PortfolioSnapshotRepository struct {
	db *sqlx.DB
}

func NewPortfolioSnapshotRepository(conn *sqlx.DB) *PortfolioSnapshotRepository {
	return &PortfolioSnapshotRepository{db: conn}
}

// Upsert writes the day's value, replacing any earlier write for the same day.
func (r *PortfolioSnapshotRepository) Upsert(ctx context.Context, s PortfolioSnapshot) error {
	holdings, err := json.Marshal(orEmptyHoldings(s.Holdings))
	if err != nil {
		return fmt.Errorf("portfolio snapshot marshal holdings: %w", err)
	}
	id := s.ID
	if id == "" {
		id = uuid.NewString()
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO portfolio_snapshot
			(id, user_id, portfolio_id, trade_date, observed_at, total_value, cash_amount, holdings_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(portfolio_id, trade_date) DO UPDATE SET
			observed_at = excluded.observed_at,
			total_value = excluded.total_value,
			cash_amount = excluded.cash_amount,
			holdings_json = excluded.holdings_json`,
		id, s.UserID, s.PortfolioID, s.TradeDate, s.ObservedAt.Unix(),
		s.TotalValue, s.CashAmount, string(holdings)); err != nil {
		return fmt.Errorf("portfolio snapshot upsert: %w", err)
	}
	return nil
}

// ListSince returns the portfolio's snapshots at or after sinceUnix, oldest
// first. sinceUnix=0 means all history.
func (r *PortfolioSnapshotRepository) ListSince(ctx context.Context, userID, portfolioID string, sinceUnix int64) ([]PortfolioSnapshot, error) {
	type row struct {
		ID           string  `db:"id"`
		TradeDate    string  `db:"trade_date"`
		ObservedAt   int64   `db:"observed_at"`
		TotalValue   float64 `db:"total_value"`
		CashAmount   float64 `db:"cash_amount"`
		HoldingsJSON string  `db:"holdings_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT id, trade_date, observed_at, total_value, cash_amount, holdings_json
		FROM portfolio_snapshot
		WHERE portfolio_id = ? AND user_id = ? AND observed_at >= ?
		ORDER BY observed_at ASC`,
		portfolioID, userID, sinceUnix); err != nil {
		return nil, fmt.Errorf("portfolio snapshot list: %w", err)
	}
	out := make([]PortfolioSnapshot, 0, len(rows))
	for _, row := range rows {
		var holdings []domain.AnalyzedHolding
		_ = json.Unmarshal([]byte(row.HoldingsJSON), &holdings)
		out = append(out, PortfolioSnapshot{
			ID:          row.ID,
			UserID:      userID,
			PortfolioID: portfolioID,
			TradeDate:   row.TradeDate,
			ObservedAt:  time.Unix(row.ObservedAt, 0).UTC(),
			TotalValue:  row.TotalValue,
			CashAmount:  row.CashAmount,
			Holdings:    holdings,
		})
	}
	return out, nil
}

// DailyTotal is one day's total across every portfolio an account recorded that
// day. PortfolioCount is how many contributed, so a jump can be read as "a
// portfolio joined" rather than "the market moved".
type DailyTotal struct {
	TradeDate      string  `db:"trade_date" json:"date"`
	TotalValue     float64 `db:"total_value" json:"value"`
	PortfolioCount int     `db:"portfolio_count" json:"portfolio_count"`
}

// DailyTotals sums the account's portfolio values per trading day, oldest first.
func (r *PortfolioSnapshotRepository) DailyTotals(ctx context.Context, userID string, sinceUnix int64) ([]DailyTotal, error) {
	var out []DailyTotal
	if err := r.db.SelectContext(ctx, &out, `
		SELECT trade_date, SUM(total_value) AS total_value, COUNT(*) AS portfolio_count
		FROM portfolio_snapshot
		WHERE user_id = ? AND observed_at >= ?
		GROUP BY trade_date
		ORDER BY trade_date ASC`,
		userID, sinceUnix); err != nil {
		return nil, fmt.Errorf("portfolio snapshot daily totals: %w", err)
	}
	return out, nil
}

// LatestTradeDate is the most recent day already recorded for a portfolio, used
// to skip work the daily job has already done.
func (r *PortfolioSnapshotRepository) LatestTradeDate(ctx context.Context, portfolioID string) (string, bool, error) {
	var date string
	err := r.db.GetContext(ctx, &date,
		`SELECT trade_date FROM portfolio_snapshot WHERE portfolio_id = ? ORDER BY trade_date DESC LIMIT 1`,
		portfolioID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("portfolio snapshot latest date: %w", err)
	}
	return date, true, nil
}

func orEmptyHoldings(h []domain.AnalyzedHolding) []domain.AnalyzedHolding {
	if h == nil {
		return []domain.AnalyzedHolding{}
	}
	return h
}
