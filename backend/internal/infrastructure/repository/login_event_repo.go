package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type LoginEventRepository struct {
	db *sqlx.DB
}

func NewLoginEventRepository(conn *sqlx.DB) *LoginEventRepository {
	return &LoginEventRepository{db: conn}
}

// LoginEventFilter 描述列表查询条件，全部为可选（零值表示不过滤）。
type LoginEventFilter struct {
	UserID       *string
	OnlyFailures bool
	From         *time.Time
	To           *time.Time
	Limit        int
	Offset       int
}

// LoginEventRow 是一条带用户名的审计记录；UserName 在失败/账号已删时为 nil。
type LoginEventRow struct {
	Event    domain.LoginEvent
	UserName *string
}

type loginEventRow struct {
	ID        string         `db:"id"`
	UserID    sql.NullString `db:"user_id"`
	EventType string         `db:"event_type"`
	IP        string         `db:"ip"`
	UserAgent string         `db:"user_agent"`
	CreatedAt int64          `db:"created_at"`
	UserName  sql.NullString `db:"user_name"`
}

func (r *LoginEventRepository) Append(ctx context.Context, e domain.LoginEvent) error {
	var userID interface{}
	if e.UserID != "" {
		userID = e.UserID
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO login_event (id, user_id, event_type, ip, user_agent, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		e.ID, userID, string(e.EventType), e.IP, e.UserAgent, e.CreatedAt.Unix())
	if err != nil {
		return fmt.Errorf("login_event append: %w", err)
	}
	return nil
}

func (r *LoginEventRepository) List(ctx context.Context, f LoginEventFilter) ([]LoginEventRow, int, error) {
	var where []string
	var args []interface{}
	if f.UserID != nil {
		where = append(where, "le.user_id = ?")
		args = append(args, *f.UserID)
	}
	if f.OnlyFailures {
		where = append(where, "le.event_type = ?")
		args = append(args, string(domain.LoginFailure))
	}
	if f.From != nil {
		where = append(where, "le.created_at >= ?")
		args = append(args, f.From.Unix())
	}
	if f.To != nil {
		where = append(where, "le.created_at <= ?")
		args = append(args, f.To.Unix())
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*) FROM login_event le`+clause, args...); err != nil {
		return nil, 0, fmt.Errorf("login_event count: %w", err)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	pageArgs := append(append([]interface{}{}, args...), limit, f.Offset)
	var rows []loginEventRow
	q := `SELECT le.id, le.user_id, le.event_type, le.ip, le.user_agent, le.created_at, u.name AS user_name
		FROM login_event le
		LEFT JOIN app_user u ON le.user_id = u.id` + clause +
		` ORDER BY le.created_at DESC, le.id DESC LIMIT ? OFFSET ?`
	if err := r.db.SelectContext(ctx, &rows, q, pageArgs...); err != nil {
		return nil, 0, fmt.Errorf("login_event list: %w", err)
	}

	out := make([]LoginEventRow, 0, len(rows))
	for _, row := range rows {
		item := LoginEventRow{
			Event: domain.LoginEvent{
				ID:        row.ID,
				UserID:    row.UserID.String, // NULL -> ""
				EventType: domain.LoginEventType(row.EventType),
				IP:        row.IP,
				UserAgent: row.UserAgent,
				CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
			},
		}
		if row.UserName.Valid {
			name := row.UserName.String
			item.UserName = &name
		}
		out = append(out, item)
	}
	return out, total, nil
}

// Prune drops audit entries older than the cutoff and returns how many went.
// The table only grows — one row per login, logout and failed attempt — and an
// audit trail from two years ago answers no question anyone asks.
func (r *LoginEventRepository) Prune(ctx context.Context, before time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM login_event WHERE created_at < ?`, before.Unix())
	if err != nil {
		return 0, fmt.Errorf("login event: prune: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return n, nil
}
