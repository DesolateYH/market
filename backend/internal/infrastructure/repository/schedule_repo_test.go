package repository

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newScheduleRepoForTest(t *testing.T) *ScheduleRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewScheduleRepository(conn)
}

func TestScheduleRepository_CRUD(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"

	id, err := repo.Create(ctx, domain.ScheduledJob{
		UserID:   userID,
		Name:     "daily",
		Kind:     domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 16 * * *",
		Payload:  json.RawMessage(`{"portfolio_id":"p1"}`),
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, userID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "daily" || got.Kind != domain.JobKindRunPortfolioAnalysis || !got.Enabled {
		t.Fatalf("unexpected: %+v", got)
	}
	if got.UserID != userID {
		t.Fatalf("expected user_id %q persisted, got %q", userID, got.UserID)
	}
	if string(got.Payload) != `{"portfolio_id":"p1"}` {
		t.Fatalf("payload mismatch: %s", got.Payload)
	}

	list, err := repo.List(ctx, userID)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "daily v2"
	got.CronExpr = "0 9 * * 1"
	if err := repo.Update(ctx, userID, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, userID, id)
	if reloaded.Name != "daily v2" || reloaded.CronExpr != "0 9 * * 1" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.SetEnabled(ctx, userID, id, false); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	reloaded, _ = repo.Get(ctx, userID, id)
	if reloaded.Enabled {
		t.Fatal("expected disabled")
	}

	if err := repo.MarkRan(ctx, id, 1717200000, 1717203600); err != nil {
		t.Fatalf("MarkRan: %v", err)
	}
	reloaded, _ = repo.Get(ctx, userID, id)
	if reloaded.LastRunAt == nil || reloaded.NextRunAt == nil {
		t.Fatalf("expected last/next run set: %+v", reloaded)
	}

	if err := repo.Delete(ctx, userID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, userID, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestScheduleRepository_LoadAllEnabled(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()
	_, _ = repo.Create(ctx, domain.ScheduledJob{UserID: "u1", Name: "on", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	_, _ = repo.Create(ctx, domain.ScheduledJob{UserID: "u1", Name: "off", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})

	enabled, err := repo.LoadAllEnabled(ctx)
	if err != nil {
		t.Fatalf("LoadAllEnabled: %v", err)
	}
	if len(enabled) != 1 || enabled[0].Name != "on" {
		t.Fatalf("expected only the enabled job, got %+v", enabled)
	}
}

func TestScheduleRepository_CrossUserIsolation(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, domain.ScheduledJob{
		UserID:   "userA",
		Name:     "A's job",
		Kind:     domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 16 * * *",
		Payload:  json.RawMessage(`{"portfolio_id":"p1"}`),
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// userB cannot Get userA's job.
	if _, err := repo.Get(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Get as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot Update it.
	if err := repo.Update(ctx, "userB", domain.ScheduledJob{ID: id, Name: "hijack", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *"}); err != ErrNotFound {
		t.Fatalf("Update as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot SetEnabled.
	if err := repo.SetEnabled(ctx, "userB", id, false); err != ErrNotFound {
		t.Fatalf("SetEnabled as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot Delete it.
	if err := repo.Delete(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Delete as userB: expected ErrNotFound, got %v", err)
	}
	// userB's List is empty.
	listB, err := repo.List(ctx, "userB")
	if err != nil {
		t.Fatalf("List as userB: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("expected empty list for userB, got %d", len(listB))
	}
	// userB's enabled-by-user list is empty.
	enB, err := repo.ListEnabledByUser(ctx, "userB")
	if err != nil {
		t.Fatalf("ListEnabledByUser as userB: %v", err)
	}
	if len(enB) != 0 {
		t.Fatalf("expected empty enabled list for userB, got %d", len(enB))
	}

	// userA still owns the job, unmutated.
	got, err := repo.Get(ctx, "userA", id)
	if err != nil {
		t.Fatalf("Get as userA: %v", err)
	}
	if got.Name != "A's job" || !got.Enabled {
		t.Fatalf("userA's job was mutated: %+v", got)
	}
}
