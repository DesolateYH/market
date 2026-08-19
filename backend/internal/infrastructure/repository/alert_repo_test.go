package repository

import (
	"context"
	"testing"
	"time"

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

// The edit form shows a 组合 selector and the PUT carries portfolio_id, which
// domain validation requires — but the UPDATE never wrote the column. Changing
// a rule's portfolio "succeeded" and did nothing: it kept evaluating against
// the old book, kept listing under it, and would be cascade-deleted with it.
func TestAlertRepository_UpdateMovesTheRuleToAnotherPortfolio(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewAlertRepository(conn)
	pRepo := NewPortfolioRepository(conn)
	ctx := context.Background()
	const owner = "u-me"

	from, _ := pRepo.Create(ctx, owner, domain.Portfolio{Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})
	to, _ := pRepo.Create(ctx, owner, domain.Portfolio{Name: "B", Holdings: []domain.Holding{{Code: "MSFT", Amount: 1}}})

	id, err := repo.CreateRule(ctx, owner, domain.AlertRule{
		PortfolioID: from, Name: "跌破", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 10, Code: "AAPL",
		Severity: domain.SeverityWarning, Channels: []string{"inapp"}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	rule, _ := repo.GetRule(ctx, owner, id)
	rule.PortfolioID = to
	rule.Code = "MSFT"
	if err := repo.UpdateRule(ctx, owner, rule); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}

	got, err := repo.GetRule(ctx, owner, id)
	if err != nil {
		t.Fatalf("GetRule: %v", err)
	}
	if got.PortfolioID != to {
		t.Fatalf("portfolio_id = %q, want the new portfolio %q", got.PortfolioID, to)
	}
	// And it must now list under the new portfolio, not the old one.
	if rules, _ := repo.ListRulesByPortfolio(ctx, owner, to); len(rules) != 1 {
		t.Fatalf("the new portfolio lists %d rules, want 1", len(rules))
	}
	if rules, _ := repo.ListRulesByPortfolio(ctx, owner, from); len(rules) != 0 {
		t.Fatalf("the old portfolio still lists %d rules", len(rules))
	}
}

func TestAlertRepository_QuietHoursRoundTrip(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	id, err := repo.CreateRule(ctx, userID, domain.AlertRule{
		PortfolioID: pid, Name: "quiet", Metric: domain.MetricPortfolioPricePct,
		Comparator: domain.ComparatorLT, Threshold: -3, Enabled: true,
		QuietFrom: "22:00", QuietTo: "08:00",
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	got, err := repo.GetRule(ctx, userID, id)
	if err != nil {
		t.Fatalf("GetRule: %v", err)
	}
	if got.QuietFrom != "22:00" || got.QuietTo != "08:00" {
		t.Fatalf("quiet window did not survive the write: %+v", got)
	}

	// And clearing it must actually clear it, not leave the old window in place.
	got.QuietFrom, got.QuietTo = "", ""
	if err := repo.UpdateRule(ctx, userID, got); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	after, err := repo.GetRule(ctx, userID, id)
	if err != nil {
		t.Fatalf("GetRule after update: %v", err)
	}
	if after.QuietFrom != "" || after.QuietTo != "" {
		t.Fatalf("quiet window was not cleared: %+v", after)
	}

	// A rule written before this column existed must read back as "no window".
	legacy, err := repo.CreateRule(ctx, userID, domain.AlertRule{
		PortfolioID: pid, Name: "legacy", Metric: domain.MetricPortfolioPricePct,
		Comparator: domain.ComparatorLT, Threshold: -3, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule legacy: %v", err)
	}
	plain, err := repo.GetRule(ctx, userID, legacy)
	if err != nil {
		t.Fatalf("GetRule legacy: %v", err)
	}
	if plain.InQuietHours(time.Date(2026, 3, 4, 3, 0, 0, 0, time.UTC)) {
		t.Fatal("a rule with no window must never be quiet")
	}
}

// The whole point of migration 025: a rule replaced by a better one must not take
// the record of everything it ever fired with it. The events page is the only
// history of what the app actually told the user and when.
func TestAlertRepository_EventsOutliveTheirRule(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, userID, domain.AlertRule{
		PortfolioID: pid, Name: "跌破 150", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	})
	if err := repo.CreateEvent(ctx, userID, domain.AlertEvent{
		RuleID: rid, RuleName: "跌破 150", PortfolioID: pid,
		Severity: domain.SeverityWarning, Message: "AAPL below 150",
	}); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	if err := repo.DeleteRule(ctx, userID, rid); err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}

	events, err := repo.ListEvents(ctx, userID, "", 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d after deleting the rule; the history was cascaded away", len(events))
	}
	// And it is still readable: the name went in with the event, so the row does not
	// decay into an anonymous id the moment the rule is gone.
	if events[0].RuleName != "跌破 150" {
		t.Fatalf("rule_name = %q, want the name it had when it fired", events[0].RuleName)
	}
}

// A renamed rule does not rewrite what its past firings were called: the record
// says what the thing was called when it happened.
func TestAlertRepository_EventKeepsTheNameItFiredUnder(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rule := domain.AlertRule{
		PortfolioID: pid, Name: "旧名字", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	}
	rid, _ := repo.CreateRule(ctx, userID, rule)
	_ = repo.CreateEvent(ctx, userID, domain.AlertEvent{
		RuleID: rid, RuleName: "旧名字", PortfolioID: pid, Severity: domain.SeverityInfo, Message: "m",
	})

	rule.ID, rule.Name = rid, "新名字"
	if err := repo.UpdateRule(ctx, userID, rule); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}

	events, _ := repo.ListEvents(ctx, userID, "", 10)
	if len(events) != 1 || events[0].RuleName != "旧名字" {
		t.Fatalf("events = %+v", events)
	}
}

// The count that tells the alerts page which rule is screaming and which has never
// made a sound.
func TestAlertRepository_CountEventsByRuleSince(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	mkRule := func(name string) string {
		id, err := repo.CreateRule(ctx, userID, domain.AlertRule{
			PortfolioID: pid, Name: name, Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
		})
		if err != nil {
			t.Fatalf("CreateRule %s: %v", name, err)
		}
		return id
	}
	noisy, quiet := mkRule("noisy"), mkRule("quiet")
	for i := 0; i < 3; i++ {
		if err := repo.CreateEvent(ctx, userID, domain.AlertEvent{
			RuleID: noisy, RuleName: "noisy", PortfolioID: pid, Severity: domain.SeverityWarning, Message: "m",
		}); err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
	}

	counts, err := repo.CountEventsByRuleSince(ctx, userID, 30)
	if err != nil {
		t.Fatalf("CountEventsByRuleSince: %v", err)
	}
	if counts[noisy] != 3 {
		t.Fatalf("noisy = %d, want 3", counts[noisy])
	}
	// Absent rather than 0: the application layer turns a missing key into the real
	// zero, so the repo does not have to know every rule id to answer.
	if _, present := counts[quiet]; present {
		t.Fatalf("a rule that never fired appeared in the map: %v", counts)
	}
}

// Events older than the window do not count, or a rule that was noisy last year
// would look noisy forever.
func TestAlertRepository_CountEventsIgnoresOlderThanTheWindow(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, userID, domain.AlertRule{
		PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	})
	_ = repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: rid, PortfolioID: pid, Severity: domain.SeverityInfo, Message: "recent"})
	// CreateEvent stamps its own fired_at, so an old row has to be aged directly.
	if _, err := repo.db.ExecContext(ctx,
		`INSERT INTO alert_event (id, user_id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold)
		 VALUES ('old', ?, ?, 'r', ?, ?, 'info', 'ancient', 0, 0)`,
		userID, rid, pid, time.Now().AddDate(0, 0, -90).Unix()); err != nil {
		t.Fatalf("insert old event: %v", err)
	}

	counts, err := repo.CountEventsByRuleSince(ctx, userID, 30)
	if err != nil {
		t.Fatalf("CountEventsByRuleSince: %v", err)
	}
	if counts[rid] != 1 {
		t.Fatalf("count = %d, want only the recent firing", counts[rid])
	}
}

// Another account's noisy rule must not appear in this one's counts.
func TestAlertRepository_CountEventsIsScopedToTheOwner(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pidA, _ := pRepo.Create(ctx, "userA", domain.Portfolio{Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	ridA, _ := repo.CreateRule(ctx, "userA", domain.AlertRule{
		PortfolioID: pidA, Name: "a", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	})
	_ = repo.CreateEvent(ctx, "userA", domain.AlertEvent{RuleID: ridA, PortfolioID: pidA, Severity: domain.SeverityInfo, Message: "m"})

	counts, err := repo.CountEventsByRuleSince(ctx, "userB", 30)
	if err != nil {
		t.Fatalf("CountEventsByRuleSince: %v", err)
	}
	if len(counts) != 0 {
		t.Fatalf("another account's firings leaked: %v", counts)
	}
}

// Two rules on the same book: filtering by portfolio is barely a filter, which is
// why the per-rule query exists.
func TestAlertRepository_ListEventsByRule(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	mk := func(name string) string {
		id, _ := repo.CreateRule(ctx, userID, domain.AlertRule{
			PortfolioID: pid, Name: name, Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
		})
		return id
	}
	r1, r2 := mk("一"), mk("二")
	_ = repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: r1, RuleName: "一", PortfolioID: pid, Severity: domain.SeverityInfo, Message: "属于一"})
	_ = repo.CreateEvent(ctx, userID, domain.AlertEvent{RuleID: r2, RuleName: "二", PortfolioID: pid, Severity: domain.SeverityInfo, Message: "属于二"})

	got, err := repo.ListEventsByRule(ctx, userID, r1, 10)
	if err != nil {
		t.Fatalf("ListEventsByRule: %v", err)
	}
	if len(got) != 1 || got[0].Message != "属于一" {
		t.Fatalf("events = %+v", got)
	}
}

// A deleted rule keeps its events, so the rule id alone no longer says who owns
// them — the user scope has to be in the query.
func TestAlertRepository_ListEventsByRuleIsScopedToTheOwner(t *testing.T) {
	repo, pRepo := newAlertRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, "userA", domain.Portfolio{Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := repo.CreateRule(ctx, "userA", domain.AlertRule{
		PortfolioID: pid, Name: "a", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	})
	_ = repo.CreateEvent(ctx, "userA", domain.AlertEvent{RuleID: rid, PortfolioID: pid, Severity: domain.SeverityInfo, Message: "m"})

	got, err := repo.ListEventsByRule(ctx, "userB", rid, 10)
	if err != nil {
		t.Fatalf("ListEventsByRule: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("another account's events leaked: %+v", got)
	}
}
