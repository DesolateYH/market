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

	id, err := repo.Create(ctx, domain.ScheduledJob{
		Name:     "daily",
		Kind:     domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 16 * * *",
		Payload:  json.RawMessage(`{"portfolio_id":"p1"}`),
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "daily" || got.Kind != domain.JobKindRunPortfolioAnalysis || !got.Enabled {
		t.Fatalf("unexpected: %+v", got)
	}
	if string(got.Payload) != `{"portfolio_id":"p1"}` {
		t.Fatalf("payload mismatch: %s", got.Payload)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "daily v2"
	got.CronExpr = "0 9 * * 1"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, id)
	if reloaded.Name != "daily v2" || reloaded.CronExpr != "0 9 * * 1" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.SetEnabled(ctx, id, false); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	reloaded, _ = repo.Get(ctx, id)
	if reloaded.Enabled {
		t.Fatal("expected disabled")
	}

	if err := repo.MarkRan(ctx, id, 1717200000, 1717203600); err != nil {
		t.Fatalf("MarkRan: %v", err)
	}
	reloaded, _ = repo.Get(ctx, id)
	if reloaded.LastRunAt == nil || reloaded.NextRunAt == nil {
		t.Fatalf("expected last/next run set: %+v", reloaded)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestScheduleRepository_ListEnabled(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()
	_, _ = repo.Create(ctx, domain.ScheduledJob{Name: "on", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	_, _ = repo.Create(ctx, domain.ScheduledJob{Name: "off", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})

	enabled, err := repo.ListEnabled(ctx)
	if err != nil {
		t.Fatalf("ListEnabled: %v", err)
	}
	if len(enabled) != 1 || enabled[0].Name != "on" {
		t.Fatalf("expected only the enabled job, got %+v", enabled)
	}
}
