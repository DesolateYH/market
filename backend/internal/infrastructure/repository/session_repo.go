package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type SessionRepository struct {
	db *sqlx.DB
}

func NewSessionRepository(conn *sqlx.DB) *SessionRepository {
	return &SessionRepository{db: conn}
}

type sessionRow struct {
	ID         string `db:"id"`
	TokenHash  string `db:"token_hash"`
	UserID     string `db:"user_id"`
	CreatedAt  int64  `db:"created_at"`
	ExpiresAt  int64  `db:"expires_at"`
	LastSeenAt int64  `db:"last_seen_at"`
}

func (r *SessionRepository) Create(ctx context.Context, s domain.Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO session (id, token_hash, user_id, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
		s.ID, s.TokenHash, s.UserID, s.CreatedAt.Unix(), s.ExpiresAt.Unix(), s.LastSeenAt.Unix())
	if err != nil {
		return fmt.Errorf("session create: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetByTokenHash(ctx context.Context, tokenHash string) (domain.Session, bool, error) {
	var row sessionRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, token_hash, user_id, created_at, expires_at, last_seen_at FROM session WHERE token_hash = ?`, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, false, nil
	}
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("session get: %w", err)
	}
	return domain.Session{
		ID:         row.ID,
		TokenHash:  row.TokenHash,
		UserID:     row.UserID,
		CreatedAt:  time.Unix(row.CreatedAt, 0).UTC(),
		ExpiresAt:  time.Unix(row.ExpiresAt, 0).UTC(),
		LastSeenAt: time.Unix(row.LastSeenAt, 0).UTC(),
	}, true, nil
}

func (r *SessionRepository) Touch(ctx context.Context, id string, lastSeen, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE session SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
		lastSeen.Unix(), expiresAt.Unix(), id)
	if err != nil {
		return fmt.Errorf("session touch: %w", err)
	}
	return nil
}

func (r *SessionRepository) Delete(ctx context.Context, tokenHash string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM session WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("session delete: %w", err)
	}
	return nil
}

func (r *SessionRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM session WHERE expires_at < ?`, now.Unix())
	if err != nil {
		return 0, fmt.Errorf("session delete expired: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
