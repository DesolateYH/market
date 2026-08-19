package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func archivedAlertFixture(t *testing.T, archived bool) (*AlertService, string) {
	t.Helper()
	pRepo := newFakePortfolioRepo()
	ctx := context.Background()
	pid, err := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "组合", Holdings: []domain.Holding{{Code: "110022", Amount: 1000}}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if archived {
		if err := pRepo.SetArchived(ctx, testUserID, pid, true); err != nil {
			t.Fatalf("archive: %v", err)
		}
	}
	alerts := newFakeAlertRepo()
	if _, err := alerts.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "止损", Metric: domain.MetricHoldingGainPct, Code: "110022",
		Comparator: domain.ComparatorLT, Threshold: -10, Enabled: true, CooldownMinutes: 60,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	svc := NewAlertService(AlertServiceArgs{
		Alerts:        alerts,
		Prices:        &fakePriceSource{},
		Notifications: &fakeDispatcher{},
		Portfolios:    pRepo,
	})
	return svc, pid
}

// Archiving a book takes it out of the background sweep, which is the point — but
// a rule on it still read "启用" while it could no longer fire. An alert someone
// is relying on that has silently stopped is worse than one that was never
// created.
func TestListRulesFlagsRulesOnAnArchivedBook(t *testing.T) {
	svc, _ := archivedAlertFixture(t, true)

	rules, err := svc.ListRules(context.Background(), testUserID, "")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("expected the rule to still be listed, got %d", len(rules))
	}
	if !rules[0].PortfolioArchived {
		t.Fatal("a rule on an archived book has to say the book is archived")
	}
	// The rule itself is untouched: un-archiving must bring it straight back, and
	// rewriting Enabled would lose whether the user had turned it off themselves.
	if !rules[0].Enabled {
		t.Fatal("archiving a book must not rewrite the rule's own enabled flag")
	}
}

func TestListRulesLeavesLiveBooksAlone(t *testing.T) {
	svc, _ := archivedAlertFixture(t, false)

	rules, _ := svc.ListRules(context.Background(), testUserID, "")
	if rules[0].PortfolioArchived {
		t.Fatal("a live book's rule must not be flagged")
	}
}

// Scoped to one book, the same flag has to travel — that list is what the
// portfolio's own 告警 tab renders.
func TestListRulesByPortfolioFlagsAnArchivedBook(t *testing.T) {
	svc, pid := archivedAlertFixture(t, true)

	rules, err := svc.ListRules(context.Background(), testUserID, pid)
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(rules) != 1 || !rules[0].PortfolioArchived {
		t.Fatalf("scoped listing lost the flag: %+v", rules)
	}
}

// A portfolio read that fails must not turn every rule into "archived" — that
// would tell someone their alerts are dead when they are fine.
func TestListRulesDoesNotClaimArchivedWhenTheBookCannotBeRead(t *testing.T) {
	alerts := newFakeAlertRepo()
	ctx := context.Background()
	if _, err := alerts.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: "gone", Name: "止损", Metric: domain.MetricPortfolioGainPct,
		Comparator: domain.ComparatorLT, Threshold: -10, Enabled: true, CooldownMinutes: 60,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	svc := NewAlertService(AlertServiceArgs{
		Alerts: alerts, Prices: &fakePriceSource{},
		Notifications: &fakeDispatcher{}, Portfolios: newFakePortfolioRepo(),
	})

	rules, err := svc.ListRules(ctx, testUserID, "")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if rules[0].PortfolioArchived {
		t.Fatal("an unreadable portfolio is not an archived one")
	}
	_ = time.Now
}
