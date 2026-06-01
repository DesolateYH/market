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

type WatchlistRepository struct {
	db *sqlx.DB
}

func NewWatchlistRepository(conn *sqlx.DB) *WatchlistRepository {
	return &WatchlistRepository{db: conn}
}

func (r *WatchlistRepository) Create(ctx context.Context, w domain.Watchlist) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("watchlist create: begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO watchlist (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		id, w.Name, now, now,
	); err != nil {
		return "", fmt.Errorf("watchlist create: insert: %w", err)
	}
	if err := insertWatchlistItems(ctx, tx, id, w.Items); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("watchlist create: commit: %w", err)
	}
	return id, nil
}

func insertWatchlistItems(ctx context.Context, tx *sqlx.Tx, watchlistID string, items []domain.WatchlistItem) error {
	for i, item := range items {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO watchlist_item (watchlist_id, code, note, position) VALUES (?, ?, ?, ?)`,
			watchlistID, item.Code, item.Note, i,
		); err != nil {
			return fmt.Errorf("watchlist items insert: %w", err)
		}
	}
	return nil
}

type watchlistRow struct {
	ID        string `db:"id"`
	Name      string `db:"name"`
	CreatedAt int64  `db:"created_at"`
	UpdatedAt int64  `db:"updated_at"`
}

func (r *WatchlistRepository) Get(ctx context.Context, id string) (domain.Watchlist, error) {
	var row watchlistRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name, created_at, updated_at FROM watchlist WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Watchlist{}, ErrNotFound
	}
	if err != nil {
		return domain.Watchlist{}, fmt.Errorf("watchlist get: %w", err)
	}
	items, err := r.itemsFor(ctx, id)
	if err != nil {
		return domain.Watchlist{}, err
	}
	return rowToWatchlist(row, items), nil
}

func (r *WatchlistRepository) itemsFor(ctx context.Context, watchlistID string) ([]domain.WatchlistItem, error) {
	type iRow struct {
		Code string `db:"code"`
		Note string `db:"note"`
	}
	var rows []iRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT code, note FROM watchlist_item WHERE watchlist_id = ? ORDER BY position`, watchlistID); err != nil {
		return nil, fmt.Errorf("watchlist items: %w", err)
	}
	out := make([]domain.WatchlistItem, 0, len(rows))
	for _, it := range rows {
		out = append(out, domain.WatchlistItem{Code: it.Code, Note: it.Note})
	}
	return out, nil
}

func (r *WatchlistRepository) List(ctx context.Context) ([]domain.Watchlist, error) {
	var rows []watchlistRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, name, created_at, updated_at FROM watchlist ORDER BY created_at DESC`); err != nil {
		return nil, fmt.Errorf("watchlist list: %w", err)
	}
	out := make([]domain.Watchlist, 0, len(rows))
	for _, row := range rows {
		items, err := r.itemsFor(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, rowToWatchlist(row, items))
	}
	return out, nil
}

func (r *WatchlistRepository) Update(ctx context.Context, w domain.Watchlist) error {
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("watchlist update: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE watchlist SET name = ?, updated_at = ? WHERE id = ?`, w.Name, now, w.ID)
	if err != nil {
		return fmt.Errorf("watchlist update: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM watchlist_item WHERE watchlist_id = ?`, w.ID); err != nil {
		return fmt.Errorf("watchlist update: clear items: %w", err)
	}
	if err := insertWatchlistItems(ctx, tx, w.ID, w.Items); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("watchlist update: commit: %w", err)
	}
	return nil
}

func (r *WatchlistRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM watchlist WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("watchlist delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToWatchlist(row watchlistRow, items []domain.WatchlistItem) domain.Watchlist {
	return domain.Watchlist{
		ID:        row.ID,
		Name:      row.Name,
		Items:     items,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
}
