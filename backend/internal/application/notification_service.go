package application

import (
	"context"
	"fmt"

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

// Dispatch always archives the notification in-app, then attempts delivery over
// each requested extra channel (best-effort: a channel error never blocks the
// archive or the other channels). Returns the in-app notification id.
func (s *NotificationService) Dispatch(ctx context.Context, userID string, n domain.Notification, channels []string) (string, error) {
	id, err := s.store.Create(ctx, userID, n)
	if err != nil {
		return "", fmt.Errorf("notification dispatch: archive: %w", err)
	}
	for _, name := range channels {
		if name == "inapp" {
			continue // in-app is the archive itself
		}
		if ch, ok := s.channels[name]; ok {
			_ = ch.Send(ctx, n) // best-effort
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
