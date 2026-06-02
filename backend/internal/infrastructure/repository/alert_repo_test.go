package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newAlertRepoForTest(t *testing.T) (*AlertRepository, *PortfolioRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewAlertRepository(conn), NewPortfolioRepository(conn)
}

func TestAlertRepository_RuleCRUD(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	id, err := repo.CreateRule(ctx, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL",
		Severity: domain.SeverityWarning, Channels: []string{"inapp", "smtp"}, CooldownMinutes: 30, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	got, err := repo.GetRule(ctx, id)
	if err != nil {
		t.Fatalf("GetRule: %v", err)
	}
	if got.Name != "drop" || got.Code != "AAPL" || got.CooldownMinutes != 30 {
		t.Fatalf("unexpected: %+v", got)
	}
	if len(got.Channels) != 2 || got.Channels[0] != "inapp" {
		t.Fatalf("channels roundtrip wrong: %+v", got.Channels)
	}

	all, _ := repo.ListRules(ctx)
	if len(all) != 1 {
		t.Fatalf("ListRules expected 1, got %d", len(all))
	}
	byP, _ := repo.ListRulesByPortfolio(ctx, pid)
	if len(byP) != 1 {
		t.Fatalf("ListRulesByPortfolio expected 1, got %d", len(byP))
	}

	got.Name = "drop v2"
	got.Enabled = false
	if err := repo.UpdateRule(ctx, got); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	enabled, _ := repo.ListEnabledByPortfolio(ctx, pid)
	if len(enabled) != 0 {
		t.Fatalf("expected 0 enabled after disable, got %d", len(enabled))
	}

	if err := repo.MarkTriggered(ctx, id, 1717200000); err != nil {
		t.Fatalf("MarkTriggered: %v", err)
	}
	reloaded, _ := repo.GetRule(ctx, id)
	if reloaded.LastTriggeredAt == nil {
		t.Fatal("expected last_triggered_at set")
	}

	if err := repo.DeleteRule(ctx, id); err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}
	if _, err := repo.GetRule(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAlertRepository_Events(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})

	if err := repo.CreateEvent(ctx, domain.AlertEvent{
		RuleID: rid, PortfolioID: pid, Severity: domain.SeverityWarning,
		Message: "AAPL below 150", ObservedValue: 148.2, Threshold: 150,
	}); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	events, err := repo.ListEventsByPortfolio(ctx, pid, 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Message != "AAPL below 150" || events[0].ObservedValue != 148.2 {
		t.Fatalf("unexpected events: %+v", events)
	}
	if events[0].FiredAt.IsZero() {
		t.Fatal("expected fired_at set")
	}
}
