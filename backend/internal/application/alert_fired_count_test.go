package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

// countingAlerts is an AlertRepo that reports firing counts, so the tests below are
// about what the service does with them rather than about SQL.
type countingAlerts struct {
	AlertRepo
	rules     []domain.AlertRule
	counts    map[string]int
	countErr  error
	askedDays int
	calls     int
}

func (f *countingAlerts) ListRules(context.Context, string) ([]domain.AlertRule, error) {
	return f.rules, nil
}

func (f *countingAlerts) ListRulesByPortfolio(_ context.Context, _, portfolioID string) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		if r.PortfolioID == portfolioID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *countingAlerts) CountEventsByRuleSince(_ context.Context, _ string, days int) (map[string]int, error) {
	f.askedDays, f.calls = days, f.calls+1
	return f.counts, f.countErr
}

func countingService(repo *countingAlerts) *AlertService {
	return NewAlertService(AlertServiceArgs{Alerts: repo, Portfolios: newFakePortfolioRepo()})
}

// The question the alerts page could not answer: which of these is screaming and
// which has never made a sound. Both are misconfigurations and neither was visible
// without opening the events page and reading it by eye.
func TestListRulesReportsHowOftenEachRuleFired(t *testing.T) {
	repo := &countingAlerts{
		rules: []domain.AlertRule{
			{ID: "noisy", PortfolioID: "p1", Enabled: true},
			{ID: "quiet", PortfolioID: "p1", Enabled: true},
		},
		counts: map[string]int{"noisy": 41},
	}

	rules, err := countingService(repo).ListRules(context.Background(), "u1", "")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	byID := map[string]domain.AlertRule{}
	for _, r := range rules {
		byID[r.ID] = r
	}
	if byID["noisy"].RecentFiredCount != 41 {
		t.Fatalf("noisy rule count = %d, want 41", byID["noisy"].RecentFiredCount)
	}
	// A rule that never fired is a real 0, not a missing number — that is the whole
	// signal for "this threshold may never be reachable".
	if byID["quiet"].RecentFiredCount != 0 {
		t.Fatalf("quiet rule count = %d, want 0", byID["quiet"].RecentFiredCount)
	}
}

// One grouped query for the whole page, not one per rule: a dozen rules would
// otherwise be a dozen round trips on a page that opens on every visit.
func TestListRulesCountsInOneQuery(t *testing.T) {
	repo := &countingAlerts{rules: []domain.AlertRule{
		{ID: "a", PortfolioID: "p1"}, {ID: "b", PortfolioID: "p1"}, {ID: "c", PortfolioID: "p2"},
	}}

	if _, err := countingService(repo).ListRules(context.Background(), "u1", ""); err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("counted in %d queries for 3 rules", repo.calls)
	}
	if repo.askedDays != AlertFiredWindowDays {
		t.Fatalf("window = %d days, want the stated %d", repo.askedDays, AlertFiredWindowDays)
	}
}

// The counts are context on a page whose job is to list the rules. A count query
// that fails must leave the rules on screen, not blank the page.
func TestListRulesSurvivesAFailedCount(t *testing.T) {
	repo := &countingAlerts{
		rules:    []domain.AlertRule{{ID: "a", PortfolioID: "p1"}},
		countErr: context.DeadlineExceeded,
	}

	rules, err := countingService(repo).ListRules(context.Background(), "u1", "")
	if err != nil {
		t.Fatalf("a failed count must not fail the list: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("rules = %+v", rules)
	}
	// And it must not report 0 firings, which would read as "this rule has never
	// gone off" when the truth is that nobody knows.
	if rules[0].RecentFiredCount != 0 || !rules[0].FiredCountUnknown {
		t.Fatalf("a failed count was published as a real zero: %+v", rules[0])
	}
}

// A repo without the counting method at all (the narrow-port fakes across the rest
// of the suite) must still list rules.
func TestListRulesWithoutACounter(t *testing.T) {
	svc := NewAlertService(AlertServiceArgs{
		Alerts:     &exportAlerts{rules: []domain.AlertRule{{ID: "a", PortfolioID: "p1"}}},
		Portfolios: newFakePortfolioRepo(),
	})

	rules, err := svc.ListRules(context.Background(), "u1", "")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(rules) != 1 || rules[0].RecentFiredCount != 0 {
		t.Fatalf("rules = %+v", rules)
	}
	if !rules[0].FiredCountUnknown {
		t.Fatal("with no counter wired, 0 firings is not something the service knows")
	}
}
