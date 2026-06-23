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

type ScheduleRepository struct {
	db *sqlx.DB
}

func NewScheduleRepository(conn *sqlx.DB) *ScheduleRepository {
	return &ScheduleRepository{db: conn}
}

func (r *ScheduleRepository) Create(ctx context.Context, job domain.ScheduledJob) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	payload := job.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	enabled := 0
	if job.Enabled {
		enabled = 1
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO scheduled_job (id, user_id, name, kind, cron_expr, payload_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, job.UserID, job.Name, string(job.Kind), job.CronExpr, string(payload), enabled, now, now,
	); err != nil {
		return "", fmt.Errorf("schedule create: %w", err)
	}
	return id, nil
}

type scheduleRow struct {
	ID          string        `db:"id"`
	UserID      string        `db:"user_id"`
	Name        string        `db:"name"`
	Kind        string        `db:"kind"`
	CronExpr    string        `db:"cron_expr"`
	PayloadJSON string        `db:"payload_json"`
	Enabled     int           `db:"enabled"`
	LastRunAt   sql.NullInt64 `db:"last_run_at"`
	NextRunAt   sql.NullInt64 `db:"next_run_at"`
	CreatedAt   int64         `db:"created_at"`
	UpdatedAt   int64         `db:"updated_at"`
}

const scheduleCols = `id, user_id, name, kind, cron_expr, payload_json, enabled, last_run_at, next_run_at, created_at, updated_at`

func (r *ScheduleRepository) Get(ctx context.Context, userID, id string) (domain.ScheduledJob, error) {
	var row scheduleRow
	err := r.db.GetContext(ctx, &row,
		`SELECT `+scheduleCols+` FROM scheduled_job WHERE id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ScheduledJob{}, ErrNotFound
	}
	if err != nil {
		return domain.ScheduledJob{}, fmt.Errorf("schedule get: %w", err)
	}
	return rowToSchedule(row), nil
}

// GetForExecution loads a job by id with no user scoping; used by the cron
// execution path, which has no HTTP user context. The owning user_id is read
// into ScheduledJob.UserID so the registered handler can act as the owner.
func (r *ScheduleRepository) GetForExecution(ctx context.Context, id string) (domain.ScheduledJob, error) {
	var row scheduleRow
	err := r.db.GetContext(ctx, &row,
		`SELECT `+scheduleCols+` FROM scheduled_job WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ScheduledJob{}, ErrNotFound
	}
	if err != nil {
		return domain.ScheduledJob{}, fmt.Errorf("schedule get for execution: %w", err)
	}
	return rowToSchedule(row), nil
}

func (r *ScheduleRepository) List(ctx context.Context, userID string) ([]domain.ScheduledJob, error) {
	return r.query(ctx,
		`SELECT `+scheduleCols+` FROM scheduled_job WHERE user_id = ? ORDER BY created_at DESC`, userID)
}

// ListEnabledByUser lists a single user's enabled jobs (dashboard).
func (r *ScheduleRepository) ListEnabledByUser(ctx context.Context, userID string) ([]domain.ScheduledJob, error) {
	return r.query(ctx,
		`SELECT `+scheduleCols+` FROM scheduled_job WHERE user_id = ? AND enabled = 1 ORDER BY created_at DESC`, userID)
}

// LoadAllEnabled lists every enabled job across all users (startup load); the
// owning user_id is read into ScheduledJob.UserID so the cron path can act as
// the owner. Runs with no HTTP user context, so it is intentionally unscoped.
func (r *ScheduleRepository) LoadAllEnabled(ctx context.Context) ([]domain.ScheduledJob, error) {
	return r.query(ctx,
		`SELECT `+scheduleCols+` FROM scheduled_job WHERE enabled = 1 ORDER BY created_at DESC`)
}

func (r *ScheduleRepository) query(ctx context.Context, sqlStr string, args ...any) ([]domain.ScheduledJob, error) {
	var rows []scheduleRow
	if err := r.db.SelectContext(ctx, &rows, sqlStr, args...); err != nil {
		return nil, fmt.Errorf("schedule list: %w", err)
	}
	out := make([]domain.ScheduledJob, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToSchedule(row))
	}
	return out, nil
}

func (r *ScheduleRepository) Update(ctx context.Context, userID string, job domain.ScheduledJob) error {
	now := time.Now().Unix()
	payload := job.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	enabled := 0
	if job.Enabled {
		enabled = 1
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_job SET name = ?, kind = ?, cron_expr = ?, payload_json = ?, enabled = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		job.Name, string(job.Kind), job.CronExpr, string(payload), enabled, now, job.ID, userID)
	if err != nil {
		return fmt.Errorf("schedule update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ScheduleRepository) SetEnabled(ctx context.Context, userID, id string, enabled bool) error {
	v := 0
	if enabled {
		v = 1
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE scheduled_job SET enabled = ?, updated_at = ? WHERE id = ? AND user_id = ?`, v, time.Now().Unix(), id, userID)
	if err != nil {
		return fmt.Errorf("schedule set enabled: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkRan records the last run time and the computed next run time.
func (r *ScheduleRepository) MarkRan(ctx context.Context, id string, lastRunAt, nextRunAt int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE scheduled_job SET last_run_at = ?, next_run_at = ? WHERE id = ?`, lastRunAt, nextRunAt, id)
	if err != nil {
		return fmt.Errorf("schedule mark ran: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ScheduleRepository) Delete(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_job WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("schedule delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToSchedule(row scheduleRow) domain.ScheduledJob {
	job := domain.ScheduledJob{
		ID:        row.ID,
		UserID:    row.UserID,
		Name:      row.Name,
		Kind:      domain.JobKind(row.Kind),
		CronExpr:  row.CronExpr,
		Payload:   json.RawMessage(row.PayloadJSON),
		Enabled:   row.Enabled == 1,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
	if row.LastRunAt.Valid {
		t := time.Unix(row.LastRunAt.Int64, 0).UTC()
		job.LastRunAt = &t
	}
	if row.NextRunAt.Valid {
		t := time.Unix(row.NextRunAt.Int64, 0).UTC()
		job.NextRunAt = &t
	}
	return job
}
