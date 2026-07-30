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

type ReportRepository struct {
	db *sqlx.DB
}

func NewReportRepository(conn *sqlx.DB) *ReportRepository {
	return &ReportRepository{db: conn}
}

func (r *ReportRepository) CreateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	sections, _ := json.Marshal(orEmptySlice(t.Sections))
	pids, _ := json.Marshal(orEmptySlice(t.PortfolioIDs))
	emails, _ := json.Marshal(orEmptySlice(t.EmailRecipients))
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO report_template (id, user_id, name, output_format, sections_json, portfolio_ids_json, email_recipients_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, t.Name, string(t.OutputFormat), string(sections), string(pids), string(emails), now, now,
	); err != nil {
		return "", fmt.Errorf("report template create: %w", err)
	}
	return id, nil
}

type templateRow struct {
	ID           string `db:"id"`
	Name         string `db:"name"`
	OutputFormat string `db:"output_format"`
	Sections     string `db:"sections_json"`
	PortfolioIDs string `db:"portfolio_ids_json"`
	EmailRecips  string `db:"email_recipients_json"`
	CreatedAt    int64  `db:"created_at"`
	UpdatedAt    int64  `db:"updated_at"`
}

const templateCols = `id, name, output_format, sections_json, portfolio_ids_json, email_recipients_json, created_at, updated_at`

func (r *ReportRepository) GetTemplate(ctx context.Context, userID, id string) (domain.ReportTemplate, error) {
	var row templateRow
	err := r.db.GetContext(ctx, &row, `SELECT `+templateCols+` FROM report_template WHERE id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ReportTemplate{}, ErrNotFound
	}
	if err != nil {
		return domain.ReportTemplate{}, fmt.Errorf("report template get: %w", err)
	}
	return rowToTemplate(row), nil
}

func (r *ReportRepository) ListTemplates(ctx context.Context, userID string) ([]domain.ReportTemplate, error) {
	var rows []templateRow
	if err := r.db.SelectContext(ctx, &rows, `SELECT `+templateCols+` FROM report_template WHERE user_id = ? ORDER BY created_at DESC`, userID); err != nil {
		return nil, fmt.Errorf("report template list: %w", err)
	}
	out := make([]domain.ReportTemplate, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToTemplate(row))
	}
	return out, nil
}

func (r *ReportRepository) UpdateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) error {
	now := time.Now().Unix()
	sections, _ := json.Marshal(orEmptySlice(t.Sections))
	pids, _ := json.Marshal(orEmptySlice(t.PortfolioIDs))
	emails, _ := json.Marshal(orEmptySlice(t.EmailRecipients))
	res, err := r.db.ExecContext(ctx, `
		UPDATE report_template SET name = ?, output_format = ?, sections_json = ?, portfolio_ids_json = ?, email_recipients_json = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		t.Name, string(t.OutputFormat), string(sections), string(pids), string(emails), now, t.ID, userID)
	if err != nil {
		return fmt.Errorf("report template update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ReportRepository) DeleteTemplate(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM report_template WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("report template delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateRun records a run for a template. report_run has no user_id of its own
// (it is a child of report_template); ownership is enforced via the template,
// so callers must verify template ownership before creating a run.
func (r *ReportRepository) CreateRun(ctx context.Context, templateID, triggeredBy string) (string, error) {
	id := uuid.NewString()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO report_run (id, template_id, triggered_by, status, generated_at) VALUES (?, ?, ?, ?, ?)`,
		id, templateID, triggeredBy, string(domain.ReportRunRunning), time.Now().Unix(),
	); err != nil {
		return "", fmt.Errorf("report run create: %w", err)
	}
	return id, nil
}

func (r *ReportRepository) CompleteRun(ctx context.Context, id, filePath string, format domain.ReportFormat) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE report_run SET status = ?, completed_at = ?, file_path = ?, output_format = ? WHERE id = ?`,
		string(domain.ReportRunCompleted), time.Now().Unix(), filePath, string(format), id)
	if err != nil {
		return fmt.Errorf("report run complete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ReportRepository) FailRun(ctx context.Context, id, message string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE report_run SET status = ?, completed_at = ?, error_message = ? WHERE id = ?`,
		string(domain.ReportRunFailed), time.Now().Unix(), message, id)
	if err != nil {
		return fmt.Errorf("report run fail: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// NoteRunProblem records something that went wrong around a run without
// changing its status. A report whose file rendered but whose email failed is
// still completed and downloadable, so failing it would be wrong — but saying
// nothing would let "completed" stand for "delivered".
func (r *ReportRepository) NoteRunProblem(ctx context.Context, id, message string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE report_run SET error_message = ? WHERE id = ?`, message, id)
	if err != nil {
		return fmt.Errorf("report run note problem: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type reportRunRow struct {
	ID           string        `db:"id"`
	TemplateID   string        `db:"template_id"`
	TriggeredBy  string        `db:"triggered_by"`
	Status       string        `db:"status"`
	GeneratedAt  int64         `db:"generated_at"`
	CompletedAt  sql.NullInt64 `db:"completed_at"`
	FilePath     string        `db:"file_path"`
	OutputFormat string        `db:"output_format"`
	ErrorMessage string        `db:"error_message"`
}

const reportRunCols = `id, template_id, triggered_by, status, generated_at, completed_at, file_path, output_format, error_message`

// reportRunColsQ qualifies the run columns for queries that JOIN report_template
// (whose columns overlap names like id/name) so the scan target stays unambiguous.
const reportRunColsQ = `rr.id, rr.template_id, rr.triggered_by, rr.status, rr.generated_at, rr.completed_at, rr.file_path, rr.output_format, rr.error_message`

// report_run has no user_id; ownership is enforced by joining to the owned
// report_template parent and filtering on its user_id.
func (r *ReportRepository) GetRun(ctx context.Context, userID, id string) (domain.ReportRun, error) {
	var row reportRunRow
	err := r.db.GetContext(ctx, &row,
		`SELECT `+reportRunColsQ+` FROM report_run rr JOIN report_template rt ON rt.id = rr.template_id WHERE rr.id = ? AND rt.user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ReportRun{}, ErrNotFound
	}
	if err != nil {
		return domain.ReportRun{}, fmt.Errorf("report run get: %w", err)
	}
	return rowToReportRun(row), nil
}

func (r *ReportRepository) ListRunsByTemplate(ctx context.Context, userID, templateID string, limit int) ([]domain.ReportRun, error) {
	if limit <= 0 {
		limit = 50
	}
	return r.queryRuns(ctx,
		`SELECT `+reportRunColsQ+` FROM report_run rr JOIN report_template rt ON rt.id = rr.template_id WHERE rr.template_id = ? AND rt.user_id = ? ORDER BY rr.generated_at DESC, rr.rowid DESC LIMIT ?`, templateID, userID, limit)
}

func (r *ReportRepository) ListRecentRuns(ctx context.Context, userID string, limit int) ([]domain.ReportRun, error) {
	if limit <= 0 {
		limit = 20
	}
	return r.queryRuns(ctx,
		`SELECT `+reportRunColsQ+` FROM report_run rr JOIN report_template rt ON rt.id = rr.template_id WHERE rt.user_id = ? ORDER BY rr.generated_at DESC, rr.rowid DESC LIMIT ?`, userID, limit)
}

func (r *ReportRepository) queryRuns(ctx context.Context, sqlStr string, args ...any) ([]domain.ReportRun, error) {
	var rows []reportRunRow
	if err := r.db.SelectContext(ctx, &rows, sqlStr, args...); err != nil {
		return nil, fmt.Errorf("report run list: %w", err)
	}
	out := make([]domain.ReportRun, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToReportRun(row))
	}
	return out, nil
}

func rowToTemplate(row templateRow) domain.ReportTemplate {
	t := domain.ReportTemplate{
		ID: row.ID, Name: row.Name, OutputFormat: domain.ReportFormat(row.OutputFormat),
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), UpdatedAt: time.Unix(row.UpdatedAt, 0).UTC(),
	}
	_ = json.Unmarshal([]byte(row.Sections), &t.Sections)
	_ = json.Unmarshal([]byte(row.PortfolioIDs), &t.PortfolioIDs)
	_ = json.Unmarshal([]byte(row.EmailRecips), &t.EmailRecipients)
	if t.Sections == nil {
		t.Sections = []string{}
	}
	if t.PortfolioIDs == nil {
		t.PortfolioIDs = []string{}
	}
	if t.EmailRecipients == nil {
		t.EmailRecipients = []string{}
	}
	return t
}

func rowToReportRun(row reportRunRow) domain.ReportRun {
	run := domain.ReportRun{
		ID: row.ID, TemplateID: row.TemplateID, TriggeredBy: row.TriggeredBy,
		Status: domain.ReportRunStatus(row.Status), GeneratedAt: time.Unix(row.GeneratedAt, 0).UTC(),
		FilePath: row.FilePath, OutputFormat: domain.ReportFormat(row.OutputFormat), ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	return run
}

// DeleteRun removes one run row, scoped through its template's owner. The
// generated file is the service's business — it holds the path.
func (r *ReportRepository) DeleteRun(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM report_run WHERE id = ? AND template_id IN (SELECT id FROM report_template WHERE user_id = ?)`,
		id, userID)
	if err != nil {
		return fmt.Errorf("report run delete: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("report run delete: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
