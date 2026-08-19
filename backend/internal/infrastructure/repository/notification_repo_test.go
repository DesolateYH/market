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
	const userID = "u1"

	id1, err := repo.Create(ctx, userID, domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: domain.SeverityWarning,
		Title: "AAPL alert", BodyMD: "price dropped",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, _ = repo.Create(ctx, userID, domain.Notification{Kind: domain.NotificationKindSystem, Severity: domain.SeverityInfo, Title: "hi", BodyMD: "x"})

	all, _ := repo.List(ctx, userID, false, 50)
	if len(all) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(all))
	}
	// newest first
	if all[0].CreatedAt.Before(all[1].CreatedAt) {
		t.Fatal("expected newest-first ordering")
	}

	n, _ := repo.UnreadCount(ctx, userID)
	if n != 2 {
		t.Fatalf("expected 2 unread, got %d", n)
	}

	if err := repo.MarkRead(ctx, userID, id1); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	n, _ = repo.UnreadCount(ctx, userID)
	if n != 1 {
		t.Fatalf("expected 1 unread after mark, got %d", n)
	}
	unread, _ := repo.List(ctx, userID, true, 50)
	if len(unread) != 1 {
		t.Fatalf("expected 1 unread in filtered list, got %d", len(unread))
	}

	if err := repo.MarkAllRead(ctx, userID); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	n, _ = repo.UnreadCount(ctx, userID)
	if n != 0 {
		t.Fatalf("expected 0 unread after mark-all, got %d", n)
	}

	if err := repo.Delete(ctx, userID, id1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	all, _ = repo.List(ctx, userID, false, 50)
	if len(all) != 1 {
		t.Fatalf("expected 1 after delete, got %d", len(all))
	}
}

func TestNotificationRepository_CrossUserIsolation(t *testing.T) {
	repo := newNotificationRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, "userA", domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: domain.SeverityWarning,
		Title: "A's alert", BodyMD: "private",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// userB sees nothing.
	listB, err := repo.List(ctx, "userB", false, 50)
	if err != nil {
		t.Fatalf("List as userB: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("expected empty list for userB, got %d", len(listB))
	}
	if n, _ := repo.UnreadCount(ctx, "userB"); n != 0 {
		t.Fatalf("expected 0 unread for userB, got %d", n)
	}

	// userB cannot MarkRead or Delete userA's notification.
	if err := repo.MarkRead(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("MarkRead as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.Delete(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Delete as userB: expected ErrNotFound, got %v", err)
	}

	// userA's notification survives untouched and is still unread.
	if n, _ := repo.UnreadCount(ctx, "userA"); n != 1 {
		t.Fatalf("expected userA unread=1, got %d", n)
	}
}

func TestNotificationRepository_DeleteRead(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewNotificationRepository(conn)
	ctx := context.Background()
	const me, other = "u-me", "u-other"

	mk := func(userID, title string) string {
		id, err := repo.Create(ctx, userID, domain.Notification{
			Kind: domain.NotificationKindSystem, Severity: domain.SeverityInfo, Title: title,
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return id
	}
	readOne := mk(me, "已读")
	mk(me, "未读")
	otherRead := mk(other, "别人的已读")
	if err := repo.MarkRead(ctx, me, readOne); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if err := repo.MarkRead(ctx, other, otherRead); err != nil {
		t.Fatalf("MarkRead other: %v", err)
	}

	deleted, err := repo.DeleteRead(ctx, me)
	if err != nil {
		t.Fatalf("DeleteRead: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted %d, want only my one read notification", deleted)
	}

	mine, _ := repo.List(ctx, me, false, 10)
	if len(mine) != 1 || mine[0].Title != "未读" {
		t.Fatalf("kept %+v, want the unread one only", mine)
	}
	// Another account's notifications are none of this call's business.
	theirs, _ := repo.List(ctx, other, false, 10)
	if len(theirs) != 1 {
		t.Fatalf("another user lost %d notifications", 1-len(theirs))
	}
}

// The in-app copy has to land before anything is attempted, so recording an
// outbound failure is a second write against a row that already exists.
func TestNotificationRepository_NoteDeliveryError(t *testing.T) {
	repo := newNotificationRepoForTest(t)
	ctx := context.Background()
	id, err := repo.Create(ctx, "u1", domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: domain.SeverityCritical,
		Title: "告警：止损", BodyMD: "跌破 -15%",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// A freshly archived notification carries no failure: a note on a row has to
	// mean something went wrong, not merely that the row was dispatched.
	list, err := repo.List(ctx, "u1", false, 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].DeliveryError != "" {
		t.Fatalf("fresh notification = %+v", list)
	}

	if err := repo.NoteDeliveryError(ctx, "u1", id, "smtp：dial tcp: connection refused"); err != nil {
		t.Fatalf("NoteDeliveryError: %v", err)
	}
	list, _ = repo.List(ctx, "u1", false, 10)
	if len(list) != 1 || list[0].DeliveryError != "smtp：dial tcp: connection refused" {
		t.Fatalf("note not read back: %+v", list)
	}
	// The notification itself is untouched — the alert is still the alert.
	if list[0].Title != "告警：止损" || list[0].BodyMD != "跌破 -15%" {
		t.Fatalf("the notification was altered: %+v", list[0])
	}

	// And another account cannot write the note, however right the id is.
	if err := repo.NoteDeliveryError(ctx, "someone-else", id, "伪造"); err != nil {
		t.Fatalf("NoteDeliveryError: %v", err)
	}
	list, _ = repo.List(ctx, "u1", false, 10)
	if list[0].DeliveryError != "smtp：dial tcp: connection refused" {
		t.Fatalf("another account overwrote the note: %q", list[0].DeliveryError)
	}
}
