package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newNotificationRepoForTest(t *testing.T) *NotificationRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewNotificationRepository(conn)
}

func TestNotificationRepository_Lifecycle(t *testing.T) {
	repo := newNotificationRepoForTest(t)
	ctx := context.Background()

	id1, err := repo.Create(ctx, domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: domain.SeverityWarning,
		Title: "AAPL alert", BodyMD: "price dropped",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, _ = repo.Create(ctx, domain.Notification{Kind: domain.NotificationKindSystem, Severity: domain.SeverityInfo, Title: "hi", BodyMD: "x"})

	all, _ := repo.List(ctx, false, 50)
	if len(all) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(all))
	}
	// newest first
	if all[0].CreatedAt.Before(all[1].CreatedAt) {
		t.Fatal("expected newest-first ordering")
	}

	n, _ := repo.UnreadCount(ctx)
	if n != 2 {
		t.Fatalf("expected 2 unread, got %d", n)
	}

	if err := repo.MarkRead(ctx, id1); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	n, _ = repo.UnreadCount(ctx)
	if n != 1 {
		t.Fatalf("expected 1 unread after mark, got %d", n)
	}
	unread, _ := repo.List(ctx, true, 50)
	if len(unread) != 1 {
		t.Fatalf("expected 1 unread in filtered list, got %d", len(unread))
	}

	if err := repo.MarkAllRead(ctx); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	n, _ = repo.UnreadCount(ctx)
	if n != 0 {
		t.Fatalf("expected 0 unread after mark-all, got %d", n)
	}

	if err := repo.Delete(ctx, id1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	all, _ = repo.List(ctx, false, 50)
	if len(all) != 1 {
		t.Fatalf("expected 1 after delete, got %d", len(all))
	}
}
