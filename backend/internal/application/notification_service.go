package application

import (
	"context"
	"fmt"
	"log"
	"strings"

	"market-backend/internal/domain"
)

// NotificationStore persists in-app notifications and read state.
type NotificationStore interface {
	Create(ctx context.Context, userID string, n domain.Notification) (string, error)
	List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error)
	UnreadCount(ctx context.Context, userID string) (int, error)
	MarkRead(ctx context.Context, userID, id string) error
	MarkAllRead(ctx context.Context, userID string) error
	Delete(ctx context.Context, userID, id string) error
	DeleteRead(ctx context.Context, userID string) (int64, error)
}

// NotificationChannel delivers over an extra transport (e.g. smtp).
type NotificationChannel interface {
	Name() string
	Send(ctx context.Context, n domain.Notification) error
}

type NotificationService struct {
	store    NotificationStore
	channels map[string]NotificationChannel
}

func NewNotificationService(store NotificationStore, channels ...NotificationChannel) *NotificationService {
	m := make(map[string]NotificationChannel, len(channels))
	for _, ch := range channels {
		m[ch.Name()] = ch
	}
	return &NotificationService{store: store, channels: m}
}

// DeliveryNoter records that an outbound channel did not accept a notification
// (repository.NotificationRepository). Optional: without it a failure is a log line
// and nothing more.
type DeliveryNoter interface {
	NoteDeliveryError(ctx context.Context, userID, id, message string) error
}

// Dispatch always archives the notification in-app, then attempts delivery over
// each requested extra channel. A channel error never blocks the archive or the
// other channels — but it is no longer discarded either.
//
// It used to be `_ = ch.Send(...)`, which meant someone who set up SMTP so a
// stop-loss would reach them by email could go a month without learning nothing had
// been delivered: the in-app copy always succeeds and reads identically either way.
// The failure is written onto the notification, which is where the reader already
// is, and logged for whoever is watching the server.
func (s *NotificationService) Dispatch(ctx context.Context, userID string, n domain.Notification, channels []string) (string, error) {
	id, err := s.store.Create(ctx, userID, n)
	if err != nil {
		return "", fmt.Errorf("notification dispatch: archive: %w", err)
	}
	var failures []string
	for _, name := range channels {
		if name == "inapp" {
			continue // in-app is the archive itself, not a delivery that can fail
		}
		ch, ok := s.channels[name]
		if !ok {
			// Asked for a transport this deployment does not have. A different
			// failure from one that tried and could not, and worth saying so rather
			// than quietly succeeding.
			failures = append(failures, fmt.Sprintf("%s：本服务未配置该渠道", name))
			continue
		}
		if err := ch.Send(ctx, n); err != nil {
			// The upstream's own words: "邮件没发出去" with no reason is not
			// something anyone can act on.
			failures = append(failures, fmt.Sprintf("%s：%v", name, err))
		}
	}
	if len(failures) == 0 {
		return id, nil
	}
	message := strings.Join(failures, "；")
	log.Printf("notification %s: outbound delivery failed: %s", id, message)
	if noter, ok := s.store.(DeliveryNoter); ok {
		// Best-effort on top of a notification that is already archived: failing to
		// record the failure must not turn a delivered alert into a returned error.
		if err := noter.NoteDeliveryError(ctx, userID, id, message); err != nil {
			log.Printf("notification %s: could not record the delivery failure: %v", id, err)
		}
	}
	return id, nil
}

func (s *NotificationService) List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error) {
	return s.store.List(ctx, userID, unreadOnly, limit)
}
func (s *NotificationService) UnreadCount(ctx context.Context, userID string) (int, error) {
	return s.store.UnreadCount(ctx, userID)
}
func (s *NotificationService) MarkRead(ctx context.Context, userID, id string) error {
	return s.store.MarkRead(ctx, userID, id)
}
func (s *NotificationService) MarkAllRead(ctx context.Context, userID string) error {
	return s.store.MarkAllRead(ctx, userID)
}

// DeleteRead clears the read notifications; the unread ones stay.
func (s *NotificationService) DeleteRead(ctx context.Context, userID string) (int64, error) {
	return s.store.DeleteRead(ctx, userID)
}

func (s *NotificationService) Delete(ctx context.Context, userID, id string) error {
	return s.store.Delete(ctx, userID, id)
}
