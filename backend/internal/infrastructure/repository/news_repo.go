package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

// NewsRepository stores the global (public) financial-news feed. There is no
// per-user scoping: every user reads the same rows.
type NewsRepository struct {
	db *sqlx.DB
}

func NewNewsRepository(conn *sqlx.DB) *NewsRepository {
	return &NewsRepository{db: conn}
}

// NewsFilter narrows a ListRecent query. Empty Source/Category/Keyword means "all".
type NewsFilter struct {
	Source   string
	Category string
	// Keyword matches the title or summary, case-insensitively for ASCII.
	Keyword string
	Limit   int
}

// Upsert inserts items, ignoring any whose ID (URL hash) already exists, so
// repeated refreshes are idempotent and cheap.
func (r *NewsRepository) Upsert(ctx context.Context, items []domain.NewsItem) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("news upsert: begin: %w", err)
	}
	defer tx.Rollback()
	for _, it := range items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO news_item
			  (news_item_id, title, summary, url, source_key, source_label, category, published_at, fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(news_item_id) DO NOTHING`,
			it.ID, it.Title, it.Summary, it.URL, it.SourceKey, it.SourceLabel, it.Category, it.PublishedAt, it.FetchedAt,
		); err != nil {
			return fmt.Errorf("news upsert: insert: %w", err)
		}
	}
	return tx.Commit()
}

// ListRecent returns items newest-first, optionally filtered by source/category.
func (r *NewsRepository) ListRecent(ctx context.Context, filter NewsFilter) ([]domain.NewsItem, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	where := []string{}
	args := []any{}
	if s := strings.TrimSpace(filter.Source); s != "" {
		where = append(where, "source_key = ?")
		args = append(args, s)
	}
	if c := strings.TrimSpace(filter.Category); c != "" {
		where = append(where, "category = ?")
		args = append(args, c)
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		pattern := "%" + escapeLike(strings.ToLower(kw)) + "%"
		where = append(where, `(LOWER(title) LIKE ? ESCAPE '\' OR LOWER(summary) LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}
	query := `SELECT news_item_id, title, summary, url, source_key, source_label, category, published_at, fetched_at FROM news_item`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY published_at DESC LIMIT ?"
	args = append(args, limit)

	var rows []newsRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("news list: %w", err)
	}
	out := make([]domain.NewsItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.NewsItem(row))
	}
	return out, nil
}

// escapeLike neutralises the LIKE wildcards so a user's search text is matched
// literally (paired with ESCAPE '\' in the query).
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// RecentNews returns the most-recent items across all sources/categories, for
// feeding the AI analysis (the collector filters them by holding relevance).
func (r *NewsRepository) RecentNews(ctx context.Context, limit int) ([]domain.NewsItem, error) {
	return r.ListRecent(ctx, NewsFilter{Limit: limit})
}

// Prune deletes items published before the given unix timestamp, keeping the
// table bounded. Returns the number of rows removed.
func (r *NewsRepository) Prune(ctx context.Context, before int64) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM news_item WHERE published_at < ?`, before)
	if err != nil {
		return 0, fmt.Errorf("news prune: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

type newsRow struct {
	ID          string `db:"news_item_id"`
	Title       string `db:"title"`
	Summary     string `db:"summary"`
	URL         string `db:"url"`
	SourceKey   string `db:"source_key"`
	SourceLabel string `db:"source_label"`
	Category    string `db:"category"`
	PublishedAt int64  `db:"published_at"`
	FetchedAt   int64  `db:"fetched_at"`
}
