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

type PortfolioRepository struct {
	db *sqlx.DB
}

func NewPortfolioRepository(conn *sqlx.DB) *PortfolioRepository {
	return &PortfolioRepository{db: conn}
}

// Create inserts a portfolio + its holdings in one transaction and returns the new id.
func (r *PortfolioRepository) Create(ctx context.Context, userID string, p domain.Portfolio) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("portfolio create: begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO portfolio (id, user_id, name, description, cash_amount, risk_profile, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, p.Name, p.Description, p.CashAmount, string(p.RiskProfile.Normalized()), now, now,
	); err != nil {
		return "", fmt.Errorf("portfolio create: insert: %w", err)
	}
	if err := insertHoldings(ctx, tx, id, p.Holdings); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("portfolio create: commit: %w", err)
	}
	return id, nil
}

func insertHoldings(ctx context.Context, tx *sqlx.Tx, portfolioID string, holdings []domain.Holding) error {
	for i, h := range holdings {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO portfolio_holding (portfolio_id, code, name, amount, cost_amount, yesterday_gain, holding_gain, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			portfolioID, h.Code, h.Name, h.Amount, h.CostAmount, h.YesterdayGain, h.HoldingGain, i,
		); err != nil {
			return fmt.Errorf("portfolio holdings insert: %w", err)
		}
	}
	return nil
}

type portfolioRow struct {
	ID          string  `db:"id"`
	Name        string  `db:"name"`
	Description string  `db:"description"`
	CashAmount  float64 `db:"cash_amount"`
	RiskProfile string  `db:"risk_profile"`
	CreatedAt   int64   `db:"created_at"`
	UpdatedAt   int64   `db:"updated_at"`
	ArchivedAt  *int64  `db:"archived_at"`
}

func (r *PortfolioRepository) Get(ctx context.Context, userID, id string) (domain.Portfolio, error) {
	var row portfolioRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name, description, cash_amount, risk_profile, created_at, updated_at, archived_at FROM portfolio WHERE id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Portfolio{}, ErrNotFound
	}
	if err != nil {
		return domain.Portfolio{}, fmt.Errorf("portfolio get: %w", err)
	}
	holdings, err := r.holdingsFor(ctx, id)
	if err != nil {
		return domain.Portfolio{}, err
	}
	return rowToPortfolio(row, holdings), nil
}

func (r *PortfolioRepository) holdingsFor(ctx context.Context, portfolioID string) ([]domain.Holding, error) {
	type hRow struct {
		Code          string  `db:"code"`
		Name          string  `db:"name"`
		Amount        float64 `db:"amount"`
		CostAmount    float64 `db:"cost_amount"`
		YesterdayGain float64 `db:"yesterday_gain"`
		HoldingGain   float64 `db:"holding_gain"`
	}
	var rows []hRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT code, name, amount, cost_amount, yesterday_gain, holding_gain FROM portfolio_holding WHERE portfolio_id = ? ORDER BY position`, portfolioID); err != nil {
		return nil, fmt.Errorf("portfolio holdings: %w", err)
	}
	out := make([]domain.Holding, 0, len(rows))
	for _, h := range rows {
		out = append(out, domain.Holding{
			Code:          h.Code,
			Name:          h.Name,
			Amount:        h.Amount,
			CostAmount:    h.CostAmount,
			YesterdayGain: h.YesterdayGain,
			HoldingGain:   h.HoldingGain,
		})
	}
	return out, nil
}

func (r *PortfolioRepository) List(ctx context.Context, userID string) ([]domain.Portfolio, error) {
	var rows []portfolioRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, name, description, cash_amount, risk_profile, created_at, updated_at, archived_at FROM portfolio WHERE user_id = ? ORDER BY created_at DESC`, userID); err != nil {
		return nil, fmt.Errorf("portfolio list: %w", err)
	}
	out := make([]domain.Portfolio, 0, len(rows))
	for _, row := range rows {
		holdings, err := r.holdingsFor(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, rowToPortfolio(row, holdings))
	}
	return out, nil
}

// Update replaces the portfolio metadata and holdings (delete-then-insert) in one tx.
// OwnedPortfolio is a portfolio together with the account that owns it, for the
// background sweeps that work across accounts.
type OwnedPortfolio struct {
	UserID    string
	Portfolio domain.Portfolio
}

// ListAllOwned returns every account's portfolios in one pass. The daily value
// snapshot needs all of them and has no user to scope to.
func (r *PortfolioRepository) ListAllOwned(ctx context.Context) ([]OwnedPortfolio, error) {
	type ownedRow struct {
		portfolioRow
		UserID string `db:"user_id"`
	}
	var rows []ownedRow
	if err := r.db.SelectContext(ctx, &rows,
		// Archived books leave the sweep entirely: a daily value snapshot and an
		// alert evaluation for a book nobody holds is upstream quota spent on
		// nothing, every hour, forever. Hiding it from a list would not have saved
		// any of that.
		`SELECT id, name, description, cash_amount, risk_profile, created_at, updated_at, archived_at, user_id
		 FROM portfolio WHERE archived_at IS NULL ORDER BY user_id, created_at`); err != nil {
		return nil, fmt.Errorf("portfolio list all: %w", err)
	}
	out := make([]OwnedPortfolio, 0, len(rows))
	for _, row := range rows {
		holdings, err := r.holdingsFor(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, OwnedPortfolio{UserID: row.UserID, Portfolio: rowToPortfolio(row.portfolioRow, holdings)})
	}
	return out, nil
}

func (r *PortfolioRepository) Update(ctx context.Context, userID string, p domain.Portfolio) error {
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("portfolio update: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE portfolio SET name = ?, description = ?, cash_amount = ?, risk_profile = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		p.Name, p.Description, p.CashAmount, string(p.RiskProfile.Normalized()), now, p.ID, userID)
	if err != nil {
		return fmt.Errorf("portfolio update: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM portfolio_holding WHERE portfolio_id = ?`, p.ID); err != nil {
		return fmt.Errorf("portfolio update: clear holdings: %w", err)
	}
	if err := insertHoldings(ctx, tx, p.ID, p.Holdings); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("portfolio update: commit: %w", err)
	}
	return nil
}

func (r *PortfolioRepository) Delete(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM portfolio WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("portfolio delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetArchived retires a book or brings it back.
//
// Archiving is deliberately not deleting: the ledger, the snapshots and the
// analysis history are what make a finished book worth keeping at all, and delete
// takes all three. Writing NULL is the same operation in reverse, so the two
// directions cannot drift into disagreeing states.
func (r *PortfolioRepository) SetArchived(ctx context.Context, userID, id string, archived bool) error {
	var archivedAt *int64
	if archived {
		now := time.Now().Unix()
		archivedAt = &now
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE portfolio SET archived_at = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		archivedAt, time.Now().Unix(), id, userID)
	if err != nil {
		return fmt.Errorf("portfolio archive: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("portfolio archive: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToPortfolio(row portfolioRow, holdings []domain.Holding) domain.Portfolio {
	var archivedAt *time.Time
	if row.ArchivedAt != nil {
		at := time.Unix(*row.ArchivedAt, 0).UTC()
		archivedAt = &at
	}
	return domain.Portfolio{
		ArchivedAt:  archivedAt,
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		CashAmount:  row.CashAmount,
		RiskProfile: domain.RiskProfile(row.RiskProfile).Normalized(),
		Holdings:    holdings,
		CreatedAt:   time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt:   time.Unix(row.UpdatedAt, 0).UTC(),
	}
}
