package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newSessionRepoForTest(t *testing.T) (*SessionRepository, *UserRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewSessionRepository(conn), NewUserRepository(conn)
}

func TestSessionRepository_CreateGetDelete(t *testing.T) {
	sessions, users := newSessionRepoForTest(t)
	ctx := context.Background()
	if err := users.Create(ctx, domain.User{ID: "u1", Username: "alice", PasswordHash: "h", Role: domain.RoleUser}); err != nil {
		t.Fatalf("user create: %v", err)
	}

	now := time.Now()
	s := domain.Session{
		ID: "s1", TokenHash: "hash-1", UserID: "u1",
		CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}
	if err := sessions.Create(ctx, s); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, found, err := sessions.GetByTokenHash(ctx, "hash-1")
	if err != nil || !found {
		t.Fatalf("GetByTokenHash found=%v err=%v", found, err)
	}
	if got.UserID != "u1" || got.ID != "s1" {
		t.Fatalf("unexpected session: %+v", got)
	}

	if err := sessions.Delete(ctx, "hash-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, _ := sessions.GetByTokenHash(ctx, "hash-1"); found {
		t.Fatal("expected session gone after delete")
	}
}

func TestSessionRepository_TouchAndDeleteExpired(t *testing.T) {
	sessions, users := newSessionRepoForTest(t)
	ctx := context.Background()
	_ = users.Create(ctx, domain.User{ID: "u1", Username: "alice", PasswordHash: "h", Role: domain.RoleUser})

	past := time.Now().Add(-2 * time.Hour)
	_ = sessions.Create(ctx, domain.Session{ID: "expired", TokenHash: "old", UserID: "u1", CreatedAt: past, ExpiresAt: past.Add(time.Hour), LastSeenAt: past})
	future := time.Now().Add(time.Hour)
	_ = sessions.Create(ctx, domain.Session{ID: "live", TokenHash: "fresh", UserID: "u1", CreatedAt: time.Now(), ExpiresAt: future, LastSeenAt: time.Now()})

	// Touch 把 expires/last_seen 往后推
	newExpiry := time.Now().Add(48 * time.Hour)
	if err := sessions.Touch(ctx, "live", time.Now(), newExpiry); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	got, _, _ := sessions.GetByTokenHash(ctx, "fresh")
	if got.ExpiresAt.Unix() != newExpiry.Unix() {
		t.Fatalf("Touch did not update expiry: %v", got.ExpiresAt)
	}

	n, err := sessions.DeleteExpired(ctx, time.Now())
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 expired deleted, got %d", n)
	}
	if _, found, _ := sessions.GetByTokenHash(ctx, "old"); found {
		t.Fatal("expired session should be gone")
	}
}
