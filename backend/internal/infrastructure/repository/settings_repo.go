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

type SettingsRepository struct {
	db *sqlx.DB
}

func NewSettingsRepository(conn *sqlx.DB) *SettingsRepository {
	return &SettingsRepository{db: conn}
}

// Get returns the stored JSON for key. ok=false means no row.
func (r *SettingsRepository) Get(ctx context.Context, key string) (json.RawMessage, bool, error) {
	var raw string
	err := r.db.GetContext(ctx, &raw, `SELECT value_json FROM app_setting WHERE key = ?`, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("settings get: %w", err)
	}
	return json.RawMessage(raw), true, nil
}

// Set upserts the JSON for key.
func (r *SettingsRepository) Set(ctx context.Context, key string, value json.RawMessage) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO app_setting (key, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at
	`, key, string(value), time.Now().Unix())
	if err != nil {
		return fmt.Errorf("settings set %s: %w", key, err)
	}
	return nil
}

// GetAll returns every setting keyed by name.
func (r *SettingsRepository) GetAll(ctx context.Context) (map[string]json.RawMessage, error) {
	type row struct {
		Key   string `db:"key"`
		Value string `db:"value_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `SELECT key, value_json FROM app_setting`); err != nil {
		return nil, fmt.Errorf("settings get all: %w", err)
	}
	out := make(map[string]json.RawMessage, len(rows))
	for _, r := range rows {
		out[r.Key] = json.RawMessage(r.Value)
	}
	return out, nil
}
