package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type JobRunRepository struct {
	db *sqlx.DB
}

func NewJobRunRepository(conn *sqlx.DB) *JobRunRepository {
	return &JobRunRepository{db: conn}
}

// Create inserts a job_run in the "running" state and returns its id.
func (r *JobRunRepository) Create(ctx context.Context, jobID string) (string, error) {
	id := uuid.NewString()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO job_run (id, job_id, started_at, status) VALUES (?, ?, ?, ?)`,
		id, jobID, time.Now().Unix(), string(domain.JobRunStatusRunning),
	); err != nil {
		return "", fmt.Errorf("job run create: %w", err)
	}
	return id, nil
}

// Finish records the terminal status + log and sets completed_at.
func (r *JobRunRepository) Finish(ctx context.Context, id string, status domain.JobRunStatus, log string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE job_run SET status = ?, completed_at = ?, log = ? WHERE id = ?`,
		string(status), time.Now().Unix(), log, id)
	if err != nil {
		return fmt.Errorf("job run finish: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type jobRunRow struct {
	ID          string        `db:"id"`
	JobID       string        `db:"job_id"`
	StartedAt   int64         `db:"started_at"`
	CompletedAt sql.NullInt64 `db:"completed_at"`
	Status      string        `db:"status"`
	Log         string        `db:"log"`
}

func (r *JobRunRepository) ListByJob(ctx context.Context, jobID string, limit int) ([]domain.JobRun, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []jobRunRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, job_id, started_at, completed_at, status, log
		 FROM job_run WHERE job_id = ? ORDER BY started_at DESC, rowid DESC LIMIT ?`, jobID, limit); err != nil {
		return nil, fmt.Errorf("job run list: %w", err)
	}
	out := make([]domain.JobRun, 0, len(rows))
	for _, row := range rows {
		run := domain.JobRun{
			ID:        row.ID,
			JobID:     row.JobID,
			StartedAt: time.Unix(row.StartedAt, 0).UTC(),
			Status:    domain.JobRunStatus(row.Status),
			Log:       row.Log,
		}
		if row.CompletedAt.Valid {
			t := time.Unix(row.CompletedAt.Int64, 0).UTC()
			run.CompletedAt = &t
		}
		out = append(out, run)
	}
	return out, nil
}
