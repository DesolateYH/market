package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newLoginEventRepoForTest(t *testing.T) (*LoginEventRepository, *UserRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewLoginEventRepository(conn), NewUserRepository(conn)
}

func seedUser(t *testing.T, users *UserRepository, id, username string) {
	t.Helper()
	if err := users.Create(context.Background(), domain.User{
		ID: id, Name: username, PasswordHash: "x", Role: domain.RoleUser,
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}
}

func TestLoginEventRepository_AppendAndList(t *testing.T) {
	repo, users := newLoginEventRepoForTest(t)
	ctx := context.Background()
	seedUser(t, users, "u-1", "alice")

	base := time.Unix(1_000, 0).UTC()
	events := []domain.LoginEvent{
		{ID: "e1", UserID: "u-1", EventType: domain.LoginSuccess, IP: "1.1.1.1", UserAgent: "ua1", CreatedAt: base},
		{ID: "e2", UserID: "u-1", EventType: domain.Logout, IP: "1.1.1.1", UserAgent: "ua1", CreatedAt: base.Add(time.Minute)},
		{ID: "e3", UserID: "", EventType: domain.LoginFailure, IP: "2.2.2.2", UserAgent: "ua2", CreatedAt: base.Add(2 * time.Minute)},
	}
	for _, e := range events {
		if err := repo.Append(ctx, e); err != nil {
			t.Fatalf("append %s: %v", e.ID, err)
		}
	}

	// 全部，按时间倒序
	rows, total, err := repo.List(ctx, LoginEventFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if rows[0].Event.ID != "e3" {
		t.Fatalf("first row = %s, want e3 (newest first)", rows[0].Event.ID)
	}
	// 失败事件 user_id 空、用户名 nil
	if rows[0].Event.UserID != "" || rows[0].UserName != nil {
		t.Fatalf("failure row should have empty user, got userID=%q name=%v", rows[0].Event.UserID, rows[0].UserName)
	}
	// 成功事件带出用户名
	var success LoginEventRow
	for _, r := range rows {
		if r.Event.ID == "e1" {
			success = r
		}
	}
	if success.UserName == nil || *success.UserName != "alice" {
		t.Fatalf("success row username = %v, want alice", success.UserName)
	}
}

func TestLoginEventRepository_Filters(t *testing.T) {
	repo, users := newLoginEventRepoForTest(t)
	ctx := context.Background()
	seedUser(t, users, "u-1", "alice")
	seedUser(t, users, "u-2", "bob")

	base := time.Unix(1_000, 0).UTC()
	_ = repo.Append(ctx, domain.LoginEvent{ID: "a", UserID: "u-1", EventType: domain.LoginSuccess, CreatedAt: base})
	_ = repo.Append(ctx, domain.LoginEvent{ID: "b", UserID: "u-2", EventType: domain.LoginSuccess, CreatedAt: base.Add(time.Minute)})
	_ = repo.Append(ctx, domain.LoginEvent{ID: "c", UserID: "", EventType: domain.LoginFailure, CreatedAt: base.Add(2 * time.Minute)})

	// 按用户筛选
	u1 := "u-1"
	rows, total, err := repo.List(ctx, LoginEventFilter{UserID: &u1, Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Event.ID != "a" {
		t.Fatalf("by user: total=%d rows=%d err=%v", total, len(rows), err)
	}

	// 仅失败
	rows, total, err = repo.List(ctx, LoginEventFilter{OnlyFailures: true, Limit: 10})
	if err != nil || total != 1 || rows[0].Event.ID != "c" {
		t.Fatalf("only failures: total=%d err=%v", total, err)
	}

	// 时间范围（只取最早一分钟内）
	to := base.Add(30 * time.Second)
	rows, total, err = repo.List(ctx, LoginEventFilter{To: &to, Limit: 10})
	if err != nil || total != 1 || rows[0].Event.ID != "a" {
		t.Fatalf("time range: total=%d err=%v", total, err)
	}

	// 分页
	rows, total, err = repo.List(ctx, LoginEventFilter{Limit: 1, Offset: 1})
	if err != nil || total != 3 || len(rows) != 1 || rows[0].Event.ID != "b" {
		t.Fatalf("paging: total=%d rows=%d err=%v", total, len(rows), err)
	}
}

func TestLoginEventRepository_Prune(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewLoginEventRepository(conn)
	ctx := context.Background()

	now := time.Unix(1800000000, 0).UTC()
	day := 24 * time.Hour
	for i, at := range []time.Time{now.Add(-400 * day), now.Add(-200 * day), now.Add(-day)} {
		if err := repo.Append(ctx, domain.LoginEvent{
			ID: fmt.Sprintf("ev-%d", i), EventType: domain.LoginSuccess,
			IP: "1.1.1.1", UserAgent: "ua", CreatedAt: at,
		}); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}

	deleted, err := repo.Prune(ctx, now.Add(-365*day))
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted %d, want the single event older than a year", deleted)
	}
	_, total, err := repo.List(ctx, LoginEventFilter{Limit: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 2 {
		t.Fatalf("kept %d events, want 2", total)
	}
}
