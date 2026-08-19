package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type NotificationRepository struct {
	db *sqlx.DB
}

func NewNotificationRepository(conn *sqlx.DB) *NotificationRepository {
	return &NotificationRepository{db: conn}
}

func (r *NotificationRepository) Create(ctx context.Context, userID string, n domain.Notification) (string, error) {
	id := uuid.NewString()
	payload := n.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	severity := n.Severity
	if severity == "" {
		severity = domain.SeverityInfo
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO notification (id, user_id, kind, severity, title, body_md, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, string(n.Kind), string(severity), n.Title, n.BodyMD, string(payload), time.Now().Unix(),
	); err != nil {
		return "", fmt.Errorf("notification create: %w", err)
	}
	return id, nil
}

type notificationRow struct {
	ID            string        `db:"id"`
	Kind          string        `db:"kind"`
	Severity      string        `db:"severity"`
	Title         string        `db:"title"`
	BodyMD        string        `db:"body_md"`
	PayloadJSON   string        `db:"payload_json"`
	ReadAt        sql.NullInt64 `db:"read_at"`
	CreatedAt     int64         `db:"created_at"`
	DeliveryError string        `db:"delivery_error"`
}

// NoteDeliveryError records that an outbound channel refused this notification.
//
// A separate write from Create on purpose: the archive has to land before anything
// is attempted, so the in-app copy exists even if every channel is down. Scoped by
// user_id like every other statement here — the id is one this process just minted,
// but a write that would land on someone else's row given the wrong id is not a
// property worth relying on.
func (r *NotificationRepository) NoteDeliveryError(ctx context.Context, userID, id, message string) error {
	if _, err := r.db.ExecContext(ctx,
		`UPDATE notification SET delivery_error = ? WHERE id = ? AND user_id = ?`, message, id, userID); err != nil {
		return fmt.Errorf("notification note delivery error: %w", err)
	}
	return nil
}

func (r *NotificationRepository) List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT id, kind, severity, title, body_md, payload_json, read_at, created_at, delivery_error
	      FROM notification WHERE user_id = ?`
	if unreadOnly {
		q += ` AND read_at IS NULL`
	}
	q += ` ORDER BY created_at DESC, rowid DESC LIMIT ?`
	var rows []notificationRow
	if err := r.db.SelectContext(ctx, &rows, q, userID, limit); err != nil {
		return nil, fmt.Errorf("notification list: %w", err)
	}
	out := make([]domain.Notification, 0, len(rows))
	for _, row := range rows {
		n := domain.Notification{
			ID: row.ID, Kind: domain.NotificationKind(row.Kind), Severity: domain.AlertSeverity(row.Severity),
			Title: row.Title, BodyMD: row.BodyMD, Payload: json.RawMessage(row.PayloadJSON),
			CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), DeliveryError: row.DeliveryError,
		}
		if row.ReadAt.Valid {
			t := time.Unix(row.ReadAt.Int64, 0).UTC()
			n.ReadAt = &t
		}
		out = append(out, n)
	}
	return out, nil
}

func (r *NotificationRepository) UnreadCount(ctx context.Context, userID string) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM notification WHERE user_id = ? AND read_at IS NULL`, userID); err != nil {
		return 0, fmt.Errorf("notification unread count: %w", err)
	}
	return n, nil
}

func (r *NotificationRepository) MarkRead(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE notification SET read_at = ? WHERE id = ? AND user_id = ? AND read_at IS NULL`, time.Now().Unix(), id, userID)
	if err != nil {
		return fmt.Errorf("notification mark read: %w", err)
	}
	// Not an error if already read; only ErrNotFound when the row is absent.
	if n, _ := res.RowsAffected(); n == 0 {
		var exists int
		if err := r.db.GetContext(ctx, &exists, `SELECT COUNT(*) FROM notification WHERE id = ? AND user_id = ?`, id, userID); err != nil {
			return fmt.Errorf("notification mark read check: %w", err)
		}
		if exists == 0 {
			return ErrNotFound
		}
	}
	return nil
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context, userID string) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE notification SET read_at = ? WHERE user_id = ? AND read_at IS NULL`, time.Now().Unix(), userID); err != nil {
		return fmt.Errorf("notification mark all read: %w", err)
	}
	return nil
}

func (r *NotificationRepository) Delete(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM notification WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("notification delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteRead removes this user's already-read notifications and returns how
// many went. Scoped to the caller: a shared instance must never let one
// account's cleanup touch another's inbox. Unread ones are always kept — they
// are the ones nobody has seen yet.
func (r *NotificationRepository) DeleteRead(ctx context.Context, userID string) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM notification WHERE user_id = ? AND read_at IS NOT NULL`, userID)
	if err != nil {
		return 0, fmt.Errorf("notification: delete read: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return n, nil
}
