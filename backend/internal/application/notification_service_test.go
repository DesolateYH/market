package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeNotifStore struct {
	deletedRead int
	created     []domain.Notification
	unread      int
	markedAll   bool
}

func (f *fakeNotifStore) Create(_ context.Context, _ string, n domain.Notification) (string, error) {
	f.created = append(f.created, n)
	return "n1", nil
}
func (f *fakeNotifStore) List(_ context.Context, _ string, _ bool, _ int) ([]domain.Notification, error) {
	return f.created, nil
}
func (f *fakeNotifStore) UnreadCount(_ context.Context, _ string) (int, error) { return f.unread, nil }
func (f *fakeNotifStore) MarkRead(_ context.Context, _, _ string) error        { return nil }
func (f *fakeNotifStore) MarkAllRead(_ context.Context, _ string) error {
	f.markedAll = true
	return nil
}
func (f *fakeNotifStore) Delete(_ context.Context, _, _ string) error { return nil }

type fakeChannel struct {
	name string
	sent int
	err  error
}

func (f *fakeChannel) Name() string { return f.name }
func (f *fakeChannel) Send(_ context.Context, _ domain.Notification) error {
	f.sent++
	return f.err
}

func TestNotificationService_DispatchArchivesAndFansOut(t *testing.T) {
	store := &fakeNotifStore{}
	smtp := &fakeChannel{name: "smtp"}
	svc := NewNotificationService(store, smtp)

	id, err := svc.Dispatch(context.Background(), testUserID, domain.Notification{Title: "t"}, []string{"inapp", "smtp"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if id != "n1" {
		t.Fatalf("expected archive id n1, got %q", id)
	}
	if len(store.created) != 1 {
		t.Fatalf("expected 1 archived, got %d", len(store.created))
	}
	if smtp.sent != 1 {
		t.Fatalf("expected smtp sent once, got %d", smtp.sent)
	}
}

func TestNotificationService_DispatchChannelErrorDoesNotBlock(t *testing.T) {
	store := &fakeNotifStore{}
	smtp := &fakeChannel{name: "smtp", err: errors.New("smtp down")}
	svc := NewNotificationService(store, smtp)

	if _, err := svc.Dispatch(context.Background(), testUserID, domain.Notification{Title: "t"}, []string{"smtp"}); err != nil {
		t.Fatalf("dispatch should not fail on channel error: %v", err)
	}
	if len(store.created) != 1 {
		t.Fatal("archive must still happen when a channel errors")
	}
}

func TestNotificationService_MarkAllRead(t *testing.T) {
	store := &fakeNotifStore{}
	svc := NewNotificationService(store)
	if err := svc.MarkAllRead(context.Background(), testUserID); err != nil {
		t.Fatal(err)
	}
	if !store.markedAll {
		t.Fatal("expected MarkAllRead forwarded")
	}
}

func (f *fakeNotifStore) DeleteRead(_ context.Context, _ string) (int64, error) {
	f.deletedRead++
	return 7, nil
}

func TestNotificationServiceDeleteReadDelegatesToTheStore(t *testing.T) {
	store := &fakeNotifStore{}
	svc := NewNotificationService(store)
	n, err := svc.DeleteRead(context.Background(), "u1")
	if err != nil {
		t.Fatalf("DeleteRead: %v", err)
	}
	if n != 7 || store.deletedRead != 1 {
		t.Fatalf("n=%d calls=%d, want the store's answer passed through", n, store.deletedRead)
	}
}
