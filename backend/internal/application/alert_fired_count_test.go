package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// countingAlerts is an AlertRepo that reports firing counts, so the tests below are
// about what the service does with them rather than about SQL.
type countingAlerts struct {
	AlertRepo
	rules      []domain.AlertRule
	counts     map[string]int
	countErr   error
	askedDays  int
	calls      int
	events     []domain.AlertEvent
	askedRule  string
	askedBook  string
	askedLimit int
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

func (f *countingAlerts) ListEventsByRule(_ context.Context, _, ruleID string, limit int) ([]domain.AlertEvent, error) {
	f.askedRule, f.askedLimit = ruleID, limit
	return f.events, nil
}

func (f *countingAlerts) ListEventsByPortfolio(_ context.Context, _, portfolioID string, _ int) ([]domain.AlertEvent, error) {
	f.askedBook = portfolioID
	return f.events, nil
}

// "What has THIS rule reported" was unanswerable: the link from a rule card could
// only narrow as far as its portfolio, which for a book with a dozen rules is barely
// a filter at all.
func TestListEventsFiltersByRule(t *testing.T) {
	repo := &countingAlerts{events: []domain.AlertEvent{{ID: "e1", RuleID: "r1"}}}

	got, err := countingService(repo).ListEvents(context.Background(), "u1",
		AlertEventFilter{RuleID: "r1"}, 25)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if repo.askedRule != "r1" || repo.askedLimit != 25 {
		t.Fatalf("rule=%q limit=%d", repo.askedRule, repo.askedLimit)
	}
	if len(got) != 1 {
		t.Fatalf("events = %+v", got)
	}
}

// A rule belongs to exactly one book, so the narrower filter wins rather than the
// two being ANDed into a query no index supports.
func TestListEventsPrefersTheRuleOverItsBook(t *testing.T) {
	repo := &countingAlerts{events: []domain.AlertEvent{{ID: "e1", RuleID: "r1"}}}

	if _, err := countingService(repo).ListEvents(context.Background(), "u1",
		AlertEventFilter{RuleID: "r1", PortfolioID: "p1"}, 10); err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if repo.askedRule != "r1" {
		t.Fatalf("rule filter was ignored: %q", repo.askedRule)
	}
	if repo.askedBook != "" {
		t.Fatalf("the per-book query ran as well: %q", repo.askedBook)
	}
}

// Severity still applies on top, filtered in memory over the capped page.
func TestListEventsCombinesRuleAndSeverity(t *testing.T) {
	repo := &countingAlerts{events: []domain.AlertEvent{
		{ID: "w", RuleID: "r1", Severity: domain.SeverityWarning},
		{ID: "c", RuleID: "r1", Severity: domain.SeverityCritical},
	}}

	got, err := countingService(repo).ListEvents(context.Background(), "u1",
		AlertEventFilter{RuleID: "r1", Severity: "critical"}, 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(got) != 1 || got[0].ID != "c" {
		t.Fatalf("events = %+v", got)
	}
}

// A service wired without the per-rule query refuses the filter. Falling back to
// the book's whole history under a per-rule heading would be a wrong answer
// presented as a right one.
func TestListEventsRefusesARuleFilterItCannotHonour(t *testing.T) {
	svc := NewAlertService(AlertServiceArgs{
		Alerts:     &exportAlerts{events: []domain.AlertEvent{{ID: "e1"}}},
		Portfolios: newFakePortfolioRepo(),
	})

	if _, err := svc.ListEvents(context.Background(), "u1", AlertEventFilter{RuleID: "r1"}, 10); err == nil {
		t.Fatal("expected a refusal rather than a silently widened result")
	}
}

// A rule two days old cannot have fired last month, so 近 30 天没有触发过 is a claim
// about a window that did not exist. The window has to come from the server: the
// client computing it meant calling Date.now() during render, which the React lint
// rule rejects for exactly the right reason — an impure read that re-runs on every
// re-render and can disagree with itself.
func TestListRulesReportsTheWindowEachCountCovers(t *testing.T) {
	now := time.Date(2026, 8, 20, 6, 0, 0, 0, time.UTC)
	repo := &countingAlerts{rules: []domain.AlertRule{
		{ID: "old", PortfolioID: "p1", CreatedAt: now.AddDate(0, 0, -200)},
		{ID: "young", PortfolioID: "p1", CreatedAt: now.AddDate(0, 0, -2)},
		{ID: "today", PortfolioID: "p1", CreatedAt: now.Add(-3 * time.Hour)},
	}}
	svc := countingService(repo).WithClock(func() time.Time { return now })

	rules, err := svc.ListRules(context.Background(), "u1", "")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	byID := map[string]domain.AlertRule{}
	for _, r := range rules {
		byID[r.ID] = r
	}
	// Older than the window: the full window is what the count covers.
	if byID["old"].FiredWindowDays != AlertFiredWindowDays {
		t.Fatalf("old rule window = %d, want %d", byID["old"].FiredWindowDays, AlertFiredWindowDays)
	}
	// Younger: its own age, because it could not have fired before it existed.
	if byID["young"].FiredWindowDays != 2 {
		t.Fatalf("young rule window = %d, want 2", byID["young"].FiredWindowDays)
	}
	// Created today rounds to zero days, which the UI reads as "no window to judge by
	// yet" rather than as an empty 30-day record.
	if byID["today"].FiredWindowDays != 0 {
		t.Fatalf("today's rule window = %d, want 0", byID["today"].FiredWindowDays)
	}
}

// A rule with no creation timestamp cannot have its age computed, and guessing would
// put a fabricated window in front of the reader. The full window is the honest
// fallback: it is what the count actually covers.
func TestListRulesFallsBackToTheFullWindowWithoutACreationTime(t *testing.T) {
	repo := &countingAlerts{rules: []domain.AlertRule{{ID: "a", PortfolioID: "p1"}}}

	rules, _ := countingService(repo).ListRules(context.Background(), "u1", "")
	if rules[0].FiredWindowDays != AlertFiredWindowDays {
		t.Fatalf("window = %d, want the full %d", rules[0].FiredWindowDays, AlertFiredWindowDays)
	}
}
