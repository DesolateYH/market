package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

// TradeRepository stores one portfolio's 交易流水.
type TradeRepository struct {
	db *sqlx.DB
}

func NewTradeRepository(conn *sqlx.DB) *TradeRepository {
	return &TradeRepository{db: conn}
}

const tradeColumns = `id, portfolio_id, code, name, side, trade_date, amount, shares, fee, note, created_at_ms`

// tradeRow mirrors the table. shares is a sql.NullFloat64 rather than a float64
// because "not recorded" and "zero shares" must stay distinguishable all the way
// out: read back as 0 it becomes a real share count and the cost derivation
// amortizes a sale against it.
type tradeRow struct {
	ID          string          `db:"id"`
	PortfolioID string          `db:"portfolio_id"`
	Code        string          `db:"code"`
	Name        string          `db:"name"`
	Side        string          `db:"side"`
	TradeDate   string          `db:"trade_date"`
	Amount      float64         `db:"amount"`
	Shares      sql.NullFloat64 `db:"shares"`
	Fee         float64         `db:"fee"`
	Note        string          `db:"note"`
	CreatedAtMS int64           `db:"created_at_ms"`
}

func (r tradeRow) toDomain() domain.Trade {
	trade := domain.Trade{
		ID:          r.ID,
		PortfolioID: r.PortfolioID,
		Code:        r.Code,
		Name:        r.Name,
		Side:        domain.TradeSide(r.Side),
		TradeDate:   r.TradeDate,
		Amount:      r.Amount,
		Fee:         r.Fee,
		Note:        r.Note,
		CreatedAt:   time.UnixMilli(r.CreatedAtMS).UTC(),
	}
	if r.Shares.Valid {
		shares := r.Shares.Float64
		trade.Shares = &shares
	}
	return trade
}

func nullableShares(shares *float64) sql.NullFloat64 {
	if shares == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *shares, Valid: true}
}

// Create inserts one row and returns its id. CreatedAt is stamped here rather
// than taken from the caller because it is also the same-day tie-breaker for
// amortization order, and that has to be the order rows actually arrived in.
func (r *TradeRepository) Create(ctx context.Context, userID string, trade domain.Trade) (string, error) {
	id := uuid.NewString()
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO portfolio_trade
			(id, user_id, portfolio_id, code, name, side, trade_date, amount, shares, fee, note, created_at_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, trade.PortfolioID, trade.Code, trade.Name, string(trade.Side),
		trade.TradeDate, trade.Amount, nullableShares(trade.Shares), trade.Fee, trade.Note,
		time.Now().UnixMilli()); err != nil {
		return "", fmt.Errorf("portfolio trade insert: %w", err)
	}
	return id, nil
}

func (r *TradeRepository) Get(ctx context.Context, userID, id string) (domain.Trade, error) {
	var row tradeRow
	err := r.db.GetContext(ctx, &row,
		`SELECT `+tradeColumns+` FROM portfolio_trade WHERE id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Trade{}, ErrNotFound
	}
	if err != nil {
		return domain.Trade{}, fmt.Errorf("portfolio trade get: %w", err)
	}
	return row.toDomain(), nil
}

// ListByPortfolio returns the ledger newest first — the order the tab shows it
// in. The derivation re-sorts by trade date itself, so it does not depend on this.
func (r *TradeRepository) ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error) {
	var rows []tradeRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT `+tradeColumns+` FROM portfolio_trade
		WHERE portfolio_id = ? AND user_id = ?
		ORDER BY trade_date DESC, created_at_ms DESC, rowid DESC`,
		portfolioID, userID); err != nil {
		return nil, fmt.Errorf("portfolio trade list: %w", err)
	}
	return toDomainTrades(rows), nil
}

// ListByUser returns every trade the account owns, oldest first, for the backup
// export and the cross-portfolio totals.
func (r *TradeRepository) ListByUser(ctx context.Context, userID string) ([]domain.Trade, error) {
	var rows []tradeRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT `+tradeColumns+` FROM portfolio_trade
		WHERE user_id = ?
		ORDER BY trade_date ASC, created_at_ms ASC, rowid ASC`,
		userID); err != nil {
		return nil, fmt.Errorf("portfolio trade list by user: %w", err)
	}
	return toDomainTrades(rows), nil
}

func (r *TradeRepository) CountByPortfolio(ctx context.Context, userID, portfolioID string) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(*) FROM portfolio_trade WHERE portfolio_id = ? AND user_id = ?`,
		portfolioID, userID); err != nil {
		return 0, fmt.Errorf("portfolio trade count: %w", err)
	}
	return n, nil
}

// Update rewrites every editable column, including back to NULL/empty. A partial
// update that skipped nil shares would leave the previous count in place, and the
// amortization would silently keep using it.
func (r *TradeRepository) Update(ctx context.Context, userID string, trade domain.Trade) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE portfolio_trade
		SET code = ?, name = ?, side = ?, trade_date = ?, amount = ?, shares = ?, fee = ?, note = ?
		WHERE id = ? AND user_id = ?`,
		trade.Code, trade.Name, string(trade.Side), trade.TradeDate, trade.Amount,
		nullableShares(trade.Shares), trade.Fee, trade.Note, trade.ID, userID)
	if err != nil {
		return fmt.Errorf("portfolio trade update: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("portfolio trade update rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *TradeRepository) Delete(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM portfolio_trade WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("portfolio trade delete: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("portfolio trade delete rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func toDomainTrades(rows []tradeRow) []domain.Trade {
	out := make([]domain.Trade, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out
}
