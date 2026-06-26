package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

type UserAIConfigRepository struct {
	db *sqlx.DB
}

func NewUserAIConfigRepository(conn *sqlx.DB) *UserAIConfigRepository {
	return &UserAIConfigRepository{db: conn}
}

// Get returns the stored AI config JSON for userID. ok=false means no row.
func (r *UserAIConfigRepository) Get(ctx context.Context, userID string) (json.RawMessage, bool, error) {
	var raw string
	err := r.db.GetContext(ctx, &raw, `SELECT value_json FROM user_ai_config WHERE user_id = ?`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("user ai config get: %w", err)
	}
	return json.RawMessage(raw), true, nil
}

// Set upserts the AI config JSON for userID.
func (r *UserAIConfigRepository) Set(ctx context.Context, userID string, value json.RawMessage) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_ai_config (user_id, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at
	`, userID, string(value), time.Now().Unix())
	if err != nil {
		return fmt.Errorf("user ai config set %s: %w", userID, err)
	}
	return nil
}
