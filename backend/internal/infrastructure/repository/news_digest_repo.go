package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

// NewsDigestRepository 持久化全局资讯解读。无 per-user 维度。
type NewsDigestRepository struct {
	db *sqlx.DB
}

func NewNewsDigestRepository(conn *sqlx.DB) *NewsDigestRepository {
	return &NewsDigestRepository{db: conn}
}

func (r *NewsDigestRepository) Insert(ctx context.Context, d domain.NewsDigest) error {
	industries, err := json.Marshal(d.Industries)
	if err != nil {
		return fmt.Errorf("news digest insert: marshal industries: %w", err)
	}
	warnings, err := json.Marshal(d.Warnings)
	if err != nil {
		return fmt.Errorf("news digest insert: marshal warnings: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO news_digest
		  (id, window_from, window_to, article_count, summary_md, industries_json,
		   model, status, warnings_json, error_message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.WindowFrom, d.WindowTo, d.ArticleCount, d.Summary, string(industries),
		d.Model, d.Status, string(warnings), d.ErrorMessage, d.CreatedAt.Unix(),
	)
	if err != nil {
		return fmt.Errorf("news digest insert: %w", err)
	}
	return nil
}

func (r *NewsDigestRepository) Latest(ctx context.Context) (domain.NewsDigest, bool, error) {
	var row newsDigestRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, window_from, window_to, article_count, summary_md, industries_json,
		        model, status, warnings_json, error_message, created_at
		 FROM news_digest ORDER BY created_at DESC LIMIT 1`)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NewsDigest{}, false, nil
	}
	if err != nil {
		return domain.NewsDigest{}, false, fmt.Errorf("news digest latest: %w", err)
	}
	d, err := row.toDomain()
	return d, true, err
}

// LatestCompleted 与 Latest 相同，但只看 status=completed 的行：跳过失败行，
// 避免失败记录遮住上一份可用的解读、也不阻塞窗口推进的重试。
func (r *NewsDigestRepository) LatestCompleted(ctx context.Context) (domain.NewsDigest, bool, error) {
	var row newsDigestRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, window_from, window_to, article_count, summary_md, industries_json,
		        model, status, warnings_json, error_message, created_at
		 FROM news_digest WHERE status = ? ORDER BY created_at DESC LIMIT 1`,
		domain.DigestStatusCompleted)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NewsDigest{}, false, nil
	}
	if err != nil {
		return domain.NewsDigest{}, false, fmt.Errorf("news digest latest completed: %w", err)
	}
	d, err := row.toDomain()
	return d, true, err
}

func (r *NewsDigestRepository) ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error) {
	if limit <= 0 {
		limit = 20
	}
	var rows []newsDigestRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, window_from, window_to, article_count, summary_md, industries_json,
		        model, status, warnings_json, error_message, created_at
		 FROM news_digest ORDER BY created_at DESC LIMIT ?`, limit); err != nil {
		return nil, fmt.Errorf("news digest list: %w", err)
	}
	out := make([]domain.NewsDigest, 0, len(rows))
	for _, row := range rows {
		d, err := row.toDomain()
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// Prune 仅保留最近 keep 条，删除更旧的。返回删除行数。
func (r *NewsDigestRepository) Prune(ctx context.Context, keep int) (int64, error) {
	if keep < 0 {
		keep = 0
	}
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM news_digest
		WHERE id NOT IN (
		  SELECT id FROM news_digest ORDER BY created_at DESC LIMIT ?
		)`, keep)
	if err != nil {
		return 0, fmt.Errorf("news digest prune: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

type newsDigestRow struct {
	ID             string `db:"id"`
	WindowFrom     int64  `db:"window_from"`
	WindowTo       int64  `db:"window_to"`
	ArticleCount   int    `db:"article_count"`
	SummaryMD      string `db:"summary_md"`
	IndustriesJSON string `db:"industries_json"`
	Model          string `db:"model"`
	Status         string `db:"status"`
	WarningsJSON   string `db:"warnings_json"`
	ErrorMessage   string `db:"error_message"`
	CreatedAt      int64  `db:"created_at"`
}

func (row newsDigestRow) toDomain() (domain.NewsDigest, error) {
	d := domain.NewsDigest{
		ID: row.ID, WindowFrom: row.WindowFrom, WindowTo: row.WindowTo,
		ArticleCount: row.ArticleCount, Summary: row.SummaryMD, Model: row.Model,
		Status: row.Status, ErrorMessage: row.ErrorMessage,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
	}
	if err := json.Unmarshal([]byte(row.IndustriesJSON), &d.Industries); err != nil {
		return domain.NewsDigest{}, fmt.Errorf("news digest: unmarshal industries: %w", err)
	}
	if err := json.Unmarshal([]byte(row.WarningsJSON), &d.Warnings); err != nil {
		return domain.NewsDigest{}, fmt.Errorf("news digest: unmarshal warnings: %w", err)
	}
	return d, nil
}
