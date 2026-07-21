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
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	id, err := repo.CreateRule(ctx, userID, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL",
		Severity: domain.SeverityWarning, Channels: []string{"inapp", "smtp"}, CooldownMinutes: 30, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	got, err := repo.GetRule(ctx, userID, id)
	if err != nil {
		t.Fatalf("GetRule: %v", err)
	}
	if got.Name != "drop" || got.Code != "AAPL" || got.CooldownMinutes != 30 {
		t.Fatalf("unexpected: %+v", got)
	}
	if len(got.Channels) != 2 || got.Channels[0] != "inapp" {
		t.Fatalf("channels roundtrip wrong: %+v", got.Channels)
	}

	all, _ := repo.ListRules(ctx, userID)
	if len(all) != 1 {
		t.Fatalf("ListRules expected 1, got %d", len(all))
	}
	byP, _ := repo.ListRulesByPortfolio(ctx, userID, pid)
	if len(byP) != 1 {
		t.Fatalf("ListRulesByPortfolio expected 1, got %d", len(byP))
	}

	got.Name = "drop v2"
	got.Enabled = false
	if err := repo.UpdateRule(ctx, userID, got); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	enabled, _ := repo.ListEnabledByPortfolio(ctx, userID, pid)
	if len(enabled) != 0 {
		t.Fatalf("expected 0 enabled after disable, got %d", len(enabled))
	}

	if err := repo.MarkTriggered(ctx, userID, id, 1717200000); err != nil {
		t.Fatalf("MarkTriggered: %v", err)
	}
	reloaded, _ := repo.GetRule(ctx, userID, id)
	if reloaded.LastTriggeredAt == nil {
		t.Fatal("expected last_triggered_at set")
	}

	if err := repo.DeleteRule(ctx, userID, id); err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}
	if _, err := repo.GetRule(ctx, userID, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAlertRepository_Events(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, userID, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})

	if err := repo.CreateEvent(ctx, userID, domain.AlertEvent{
		RuleID: rid, PortfolioID: pid, Severity: domain.SeverityWarning,
		Message: "AAPL below 150", ObservedValue: 148.2, Threshold: 150,
	}); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	events, err := repo.ListEventsByPortfolio(ctx, userID, pid, 10)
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

func TestAlertRepository_CrossUserIsolation(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, "userA", domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	ruleID, err := repo.CreateRule(ctx, "userA", domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL",
		Severity: domain.SeverityWarning, Channels: []string{"inapp"}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	if err := repo.CreateEvent(ctx, "userA", domain.AlertEvent{
		RuleID: ruleID, PortfolioID: pid, Severity: domain.SeverityWarning,
		Message: "A's event", ObservedValue: 148.2, Threshold: 150,
	}); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	// Rule isolation.
	if _, err := repo.GetRule(ctx, "userB", ruleID); err != ErrNotFound {
		t.Fatalf("GetRule as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.UpdateRule(ctx, "userB", domain.AlertRule{ID: ruleID, PortfolioID: pid, Name: "hijack"}); err != ErrNotFound {
		t.Fatalf("UpdateRule as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.MarkTriggered(ctx, "userB", ruleID, 1717200000); err != ErrNotFound {
		t.Fatalf("MarkTriggered as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.DeleteRule(ctx, "userB", ruleID); err != ErrNotFound {
		t.Fatalf("DeleteRule as userB: expected ErrNotFound, got %v", err)
	}
	if rules, err := repo.ListRules(ctx, "userB"); err != nil || len(rules) != 0 {
		t.Fatalf("ListRules as userB: expected empty, got %d (err=%v)", len(rules), err)
	}
	if rules, err := repo.ListRulesByPortfolio(ctx, "userB", pid); err != nil || len(rules) != 0 {
		t.Fatalf("ListRulesByPortfolio as userB: expected empty, got %d (err=%v)", len(rules), err)
	}
	if rules, err := repo.ListEnabledByPortfolio(ctx, "userB", pid); err != nil || len(rules) != 0 {
		t.Fatalf("ListEnabledByPortfolio as userB: expected empty, got %d (err=%v)", len(rules), err)
	}

	// Event isolation.
	if events, err := repo.ListEventsByPortfolio(ctx, "userB", pid, 10); err != nil || len(events) != 0 {
		t.Fatalf("ListEventsByPortfolio as userB: expected empty, got %d (err=%v)", len(events), err)
	}

	// userA still owns its data.
	if _, err := repo.GetRule(ctx, "userA", ruleID); err != nil {
		t.Fatalf("GetRule as userA: %v", err)
	}
	if events, err := repo.ListEventsByPortfolio(ctx, "userA", pid, 10); err != nil || len(events) != 1 {
		t.Fatalf("ListEventsByPortfolio as userA: expected 1, got %d (err=%v)", len(events), err)
	}
}

func TestAlertRepository_ListEventsAcrossPortfolios(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	p1, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P1", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	p2, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P2", Holdings: []domain.Holding{{Code: "MSFT", Amount: 100}}})
	r1, _ := repo.CreateRule(ctx, userID, domain.AlertRule{PortfolioID: p1, Name: "r1", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})
	r2, _ := repo.CreateRule(ctx, userID, domain.AlertRule{PortfolioID: p2, Name: "r2", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 300, Code: "MSFT", Enabled: true})
	if err := repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: r1, PortfolioID: p1, Severity: domain.SeverityWarning, Message: "e1"}); err != nil {
		t.Fatalf("CreateEvent p1: %v", err)
	}
	if err := repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: r2, PortfolioID: p2, Severity: domain.SeverityCritical, Message: "e2"}); err != nil {
		t.Fatalf("CreateEvent p2: %v", err)
	}

	events, err := repo.ListEvents(ctx, userID, "", 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected events from both portfolios, got %d", len(events))
	}

	if limited, err := repo.ListEvents(ctx, userID, "", 1); err != nil || len(limited) != 1 {
		t.Fatalf("ListEvents limit=1: expected 1, got %d (err=%v)", len(limited), err)
	}

	if other, err := repo.ListEvents(ctx, "userB", "", 10); err != nil || len(other) != 0 {
		t.Fatalf("ListEvents as userB: expected empty, got %d (err=%v)", len(other), err)
	}
}

func TestAlertRepository_ListEventsFiltersBySeverity(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, userID, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})
	_ = repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: rid, PortfolioID: pid, Severity: domain.SeverityWarning, Message: "w"})
	_ = repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: rid, PortfolioID: pid, Severity: domain.SeverityCritical, Message: "c"})

	crit, err := repo.ListEvents(ctx, userID, "critical", 10)
	if err != nil {
		t.Fatalf("ListEvents severity=critical: %v", err)
	}
	if len(crit) != 1 || crit[0].Message != "c" {
		t.Fatalf("expected only the critical event, got %+v", crit)
	}

	all, err := repo.ListEvents(ctx, userID, "", 10)
	if err != nil || len(all) != 2 {
		t.Fatalf("ListEvents severity=\"\": expected 2, got %d (err=%v)", len(all), err)
	}
}
