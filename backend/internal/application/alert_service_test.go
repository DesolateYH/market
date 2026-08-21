package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// --- fakes ---

type fakeAlertRepo struct {
	rules     map[string]domain.AlertRule
	events    []domain.AlertEvent
	triggered map[string]int64
	counter   int
}

func newFakeAlertRepo() *fakeAlertRepo {
	return &fakeAlertRepo{rules: map[string]domain.AlertRule{}, triggered: map[string]int64{}}
}
func (f *fakeAlertRepo) CreateRule(_ context.Context, _ string, r domain.AlertRule) (string, error) {
	f.counter++
	id := "a" + string(rune('0'+f.counter))
	r.ID = id
	f.rules[id] = r
	return id, nil
}
func (f *fakeAlertRepo) GetRule(_ context.Context, _ string, id string) (domain.AlertRule, error) {
	r, ok := f.rules[id]
	if !ok {
		return domain.AlertRule{}, ErrAlertNotFound
	}
	return r, nil
}
func (f *fakeAlertRepo) ListRules(_ context.Context, _ string) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		out = append(out, r)
	}
	return out, nil
}
func (f *fakeAlertRepo) ListRulesByPortfolio(_ context.Context, _ string, pid string) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		if r.PortfolioID == pid {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeAlertRepo) ListEnabledByPortfolio(_ context.Context, _ string, pid string) ([]domain.AlertRule, error) {
	out := []domain.AlertRule{}
	for _, r := range f.rules {
		if r.PortfolioID == pid && r.Enabled {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeAlertRepo) UpdateRule(_ context.Context, _ string, r domain.AlertRule) error {
	if _, ok := f.rules[r.ID]; !ok {
		return ErrAlertNotFound
	}
	f.rules[r.ID] = r
	return nil
}
func (f *fakeAlertRepo) MarkTriggered(_ context.Context, _ string, id string, firedAt int64) error {
	f.triggered[id] = firedAt
	r := f.rules[id]
	t := time.Unix(firedAt, 0).UTC()
	r.LastTriggeredAt = &t
	f.rules[id] = r
	return nil
}
func (f *fakeAlertRepo) DeleteRule(_ context.Context, _ string, id string) error {
	if _, ok := f.rules[id]; !ok {
		return ErrAlertNotFound
	}
	delete(f.rules, id)
	return nil
}
func (f *fakeAlertRepo) CreateEvent(_ context.Context, _ string, ev domain.AlertEvent) error {
	f.events = append(f.events, ev)
	return nil
}
func (f *fakeAlertRepo) ListEvents(_ context.Context, _ string, severity string, _ int) ([]domain.AlertEvent, error) {
	out := []domain.AlertEvent{}
	for _, ev := range f.events {
		if severity == "" || string(ev.Severity) == severity {
			out = append(out, ev)
		}
	}
	return out, nil
}
func (f *fakeAlertRepo) ListEventsByPortfolio(_ context.Context, _ string, pid string, _ int) ([]domain.AlertEvent, error) {
	out := []domain.AlertEvent{}
	for _, ev := range f.events {
		if ev.PortfolioID == pid {
			out = append(out, ev)
		}
	}
	return out, nil
}

type fakePriceSource struct {
	recent map[string][]repository.CachedQuote
	err    error
}

func (f *fakePriceSource) RecentByCode(_ context.Context, code string, _ int) ([]repository.CachedQuote, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.recent[code], nil
}

type fakeDispatcher struct {
	dispatched []domain.Notification
}

func (f *fakeDispatcher) Dispatch(_ context.Context, _ string, n domain.Notification, _ []string) (string, error) {
	f.dispatched = append(f.dispatched, n)
	return "n1", nil
}

func newAlertServiceForTest() (*AlertService, *fakeAlertRepo, *fakePriceSource, *fakeDispatcher, *fakePortfolioRepo) {
	alerts := newFakeAlertRepo()
	prices := &fakePriceSource{recent: map[string][]repository.CachedQuote{}}
	disp := &fakeDispatcher{}
	pRepo := newFakePortfolioRepo()
	svc := NewAlertService(AlertServiceArgs{
		Alerts:        alerts,
		Prices:        prices,
		Notifications: disp,
		Portfolios:    pRepo,
	})
	return svc, alerts, prices, disp, pRepo
}

func TestAlertService_CreateValidates(t *testing.T) {
	svc, _, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	if _, err := svc.CreateRule(ctx, testUserID, domain.AlertRule{PortfolioID: pid, Name: "", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Code: "AAPL"}); err == nil {
		t.Fatal("blank name should fail")
	}
	if _, err := svc.CreateRule(ctx, testUserID, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Code: ""}); err == nil {
		t.Fatal("holding metric without code should fail")
	}
	id, err := svc.CreateRule(ctx, testUserID, domain.AlertRule{PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true})
	if err != nil {
		t.Fatalf("valid create: %v", err)
	}
	if id == "" {
		t.Fatal("expected id")
	}
}

func TestAlertService_EvaluateFiresAndRespectsCooldown(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL",
		Channels: []string{"inapp"}, CooldownMinutes: 60, Enabled: true,
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 148}, {ObservedAt: 1000, Price: 160}}

	if _, err := svc.EvaluatePortfolio(ctx, testUserID, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 1 {
		t.Fatalf("expected 1 event fired, got %d", len(alerts.events))
	}
	if len(disp.dispatched) != 1 {
		t.Fatalf("expected 1 notification dispatched, got %d", len(disp.dispatched))
	}
	if _, ok := alerts.triggered[rid]; !ok {
		t.Fatal("rule should be marked triggered")
	}

	// Second immediate evaluation is suppressed by cooldown.
	if _, err := svc.EvaluatePortfolio(ctx, testUserID, pid); err != nil {
		t.Fatalf("second eval: %v", err)
	}
	if len(alerts.events) != 1 {
		t.Fatalf("cooldown should suppress refire, got %d events", len(alerts.events))
	}
}

func TestAlertService_NoTriggerNoNotification(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	_, _ = svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Channels: []string{"inapp"}, Enabled: true,
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 200}}

	if _, err := svc.EvaluatePortfolio(ctx, testUserID, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 0 || len(disp.dispatched) != 0 {
		t.Fatalf("expected no fire (200 > 150), got %d events %d notifs", len(alerts.events), len(disp.dispatched))
	}
}

func TestAlertService_TestRuleDryRun(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	rid, _ := svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "drop", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 148}}

	res, err := svc.TestRule(ctx, testUserID, rid)
	if err != nil {
		t.Fatalf("TestRule: %v", err)
	}
	if !res.WouldTrigger || res.ObservedValue != 148 {
		t.Fatalf("expected would-trigger with observed 148, got %+v", res)
	}
	// Dry run must NOT fire events or notifications.
	if len(alerts.events) != 0 || len(disp.dispatched) != 0 {
		t.Fatal("TestRule must not fire events/notifications")
	}
}

type fakePerformancePort struct{ dd float64 }

func (f fakePerformancePort) CurrentDrawdownPct(context.Context, string, string) (float64, error) {
	return f.dd, nil
}

func (f fakePerformancePort) MaxDrawdownPct(_ context.Context, _ string, _ string) (float64, error) {
	return f.dd, nil
}

func TestAlertService_DrawdownMetricFires(t *testing.T) {
	alerts := newFakeAlertRepo()
	prices := &fakePriceSource{recent: map[string][]repository.CachedQuote{}}
	disp := &fakeDispatcher{}
	pRepo := newFakePortfolioRepo()
	svc := NewAlertService(AlertServiceArgs{
		Alerts: alerts, Prices: prices, Notifications: disp, Portfolios: pRepo,
		Performance: fakePerformancePort{dd: 15.0}, // 15% drawdown
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	_, _ = svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "dd", Metric: domain.MetricPortfolioDrawdownPct,
		Comparator: domain.ComparatorGT, Threshold: 10, Channels: []string{"inapp"}, CooldownMinutes: 60, Enabled: true,
	})
	if _, err := svc.EvaluatePortfolio(ctx, testUserID, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 1 || len(disp.dispatched) != 1 {
		t.Fatalf("expected drawdown alert to fire (15%% > 10%%), events=%d notifs=%d", len(alerts.events), len(disp.dispatched))
	}
}

func TestAlertService_PortfolioMetricFires(t *testing.T) {
	svc, alerts, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 300}}})
	_, _ = svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "port", Metric: domain.MetricPortfolioPricePct,
		Comparator: domain.ComparatorLT, Threshold: -0.5, Channels: []string{"inapp"}, CooldownMinutes: 60, Enabled: true,
	})
	// AAPL -10% (weight 100), MSFT +2% (weight 300) => weighted (100*-10 + 300*2)/400 = -1.0 < -0.5 => fires
	prices.recent["AAPL"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 90}, {ObservedAt: 1000, Price: 100}}
	prices.recent["MSFT"] = []repository.CachedQuote{{ObservedAt: 2000, Price: 102}, {ObservedAt: 1000, Price: 100}}

	if _, err := svc.EvaluatePortfolio(ctx, testUserID, pid); err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if len(alerts.events) != 1 || len(disp.dispatched) != 1 {
		t.Fatalf("expected portfolio metric to fire once, events=%d notifs=%d", len(alerts.events), len(disp.dispatched))
	}
}

func TestAlertService_ListEventsWithoutPortfolioReturnsAll(t *testing.T) {
	svc, alerts, _, _, _ := newAlertServiceForTest()
	ctx := context.Background()
	alerts.events = append(alerts.events,
		domain.AlertEvent{PortfolioID: "p1", Message: "e1"},
		domain.AlertEvent{PortfolioID: "p2", Message: "e2"},
	)

	all, err := svc.ListEvents(ctx, testUserID, AlertEventFilter{}, 10)
	if err != nil {
		t.Fatalf("ListEvents without portfolio: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected all events when portfolio_id is empty, got %d", len(all))
	}

	one, err := svc.ListEvents(ctx, testUserID, AlertEventFilter{PortfolioID: "p1"}, 10)
	if err != nil {
		t.Fatalf("ListEvents with portfolio: %v", err)
	}
	if len(one) != 1 || one[0].Message != "e1" {
		t.Fatalf("expected only p1 events, got %+v", one)
	}
}

func TestAlertService_ListEventsSeverityWithPortfolioFiltersInMemory(t *testing.T) {
	svc, alerts, _, _, _ := newAlertServiceForTest()
	ctx := context.Background()
	alerts.events = append(alerts.events,
		domain.AlertEvent{PortfolioID: "p1", Severity: domain.SeverityWarning, Message: "w"},
		domain.AlertEvent{PortfolioID: "p1", Severity: domain.SeverityCritical, Message: "c"},
	)

	crit, err := svc.ListEvents(ctx, testUserID, AlertEventFilter{PortfolioID: "p1", Severity: "critical"}, 10)
	if err != nil {
		t.Fatalf("ListEvents portfolio+severity: %v", err)
	}
	if len(crit) != 1 || crit[0].Message != "c" {
		t.Fatalf("expected only the critical event, got %+v", crit)
	}
}

func TestAlertService_TestRuleNamesTheHolding(t *testing.T) {
	svc, _, prices, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "110011", Name: "易方达优质精选混合", Amount: 5000}},
	})
	prices.recent["110011"] = []repository.CachedQuote{{Price: 4.05}}
	id, err := svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "净值跌破", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 10, Code: "110011", Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	res, err := svc.TestRule(ctx, testUserID, id)
	if err != nil {
		t.Fatalf("TestRule: %v", err)
	}
	if !strings.Contains(res.Message, "易方达优质精选混合(110011)") {
		t.Fatalf("expected the holding name in the message, got %q", res.Message)
	}
}

// The report-runs listing had exactly this shape and got it wrong: an empty
// optional filter was passed to a filtered query, which then matched nothing.
// These pin the alert equivalents so a refactor can't regress them the same way.
func TestListRulesWithoutAPortfolioReturnsEveryRule(t *testing.T) {
	svc, alerts, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	p1, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})
	p2, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "B", Holdings: []domain.Holding{{Code: "MSFT", Amount: 1}}})
	for _, pid := range []string{p1, p2} {
		if _, err := alerts.CreateRule(ctx, testUserID, domain.AlertRule{
			PortfolioID: pid, Name: "r", Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Code: "AAPL", Channels: []string{"inapp"},
		}); err != nil {
			t.Fatal(err)
		}
	}

	all, err := svc.ListRules(ctx, testUserID, "")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("no filter returned %d rules, want both", len(all))
	}

	one, err := svc.ListRules(ctx, testUserID, p1)
	if err != nil {
		t.Fatalf("ListRules(p1): %v", err)
	}
	if len(one) != 1 || one[0].PortfolioID != p1 {
		t.Fatalf("filtered = %+v, want only p1's rule", one)
	}
}

func TestListEventsFiltersBySeverityWithAndWithoutAPortfolio(t *testing.T) {
	svc, alerts, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})
	for _, sev := range []domain.AlertSeverity{domain.SeverityInfo, domain.SeverityWarning} {
		if err := alerts.CreateEvent(ctx, testUserID, domain.AlertEvent{
			PortfolioID: pid, Severity: sev, Message: string(sev),
		}); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name             string
		portfolio, sever string
		want             int
	}{
		{"no filter at all", "", "", 2},
		{"severity only", "", "warning", 1},
		{"portfolio only", pid, "", 2},
		{"both", pid, "warning", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.ListEvents(ctx, testUserID, AlertEventFilter{PortfolioID: tc.portfolio, Severity: tc.sever}, 10)
			if err != nil {
				t.Fatalf("ListEvents: %v", err)
			}
			if len(got) != tc.want {
				t.Fatalf("got %d events, want %d", len(got), tc.want)
			}
		})
	}
}

// A rule whose evaluation errors was counted as "evaluated, did not fire": the
// summary the scheduled job records read 评估 2 条规则，触发 0 条 whether the
// prices were read or the price cache was unreadable. Someone waiting on a
// 跌破 alert had no way to see it never actually evaluated.
func TestEvaluatePortfolioCountsRulesThatCouldNotBeEvaluated(t *testing.T) {
	svc, alerts, prices, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	// Two rules, distinct thresholds: two rules watching the same code at the same
	// threshold are refused as duplicates, and that is not what this case is about.
	for i, name := range []string{"r1", "r2"} {
		if _, err := svc.CreateRule(ctx, testUserID, domain.AlertRule{
			PortfolioID: pid, Name: name, Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Code: "AAPL", Threshold: float64(100 + i), Enabled: true,
		}); err != nil {
			t.Fatalf("CreateRule: %v", err)
		}
	}
	if len(alerts.rules) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(alerts.rules))
	}
	prices.err = errors.New("price cache unreadable")

	summary, err := svc.EvaluatePortfolio(ctx, testUserID, pid)
	if err != nil {
		t.Fatalf("evaluation is best-effort and should not fail the run: %v", err)
	}
	if summary.Errored != 2 {
		t.Fatalf("expected both rules reported as errored, got %+v", summary)
	}
	if !strings.Contains(summary.String(), "评估失败") {
		t.Fatalf("the recorded summary must say so: %q", summary.String())
	}
}

// End to end for the same problem: one cached quote that carries today's fund
// estimate is enough to evaluate a 涨跌幅 rule. Before, the rule needed two cache
// rows and compared them — the difference between two dashboard refreshes.
func TestEvaluatePortfolioUsesTheQuotesOwnChangePct(t *testing.T) {
	svc, _, prices, disp, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "110011", Name: "易方达优质精选混合", Amount: 5000}}})
	if _, err := svc.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "跌超3%", Metric: domain.MetricHoldingPricePct,
		Comparator: domain.ComparatorLT, Code: "110011", Threshold: -3, Enabled: true,
	}); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	prices.recent["110011"] = []repository.CachedQuote{{
		ObservedAt: time.Now().Unix(),
		Price:      4.095,
		Quote:      domain.AssetQuote{Code: "110011", EstimateGrowth: "-4.20"},
	}}

	summary, err := svc.EvaluatePortfolio(ctx, testUserID, pid)
	if err != nil {
		t.Fatalf("EvaluatePortfolio: %v", err)
	}
	if summary.Triggered != 1 {
		t.Fatalf("expected the rule to fire on the reported -4.2%%, got %+v", summary)
	}
	if len(disp.dispatched) != 1 || !strings.Contains(disp.dispatched[0].BodyMD, "-4.20%") {
		t.Fatalf("expected a notification quoting the reported move, got %+v", disp.dispatched)
	}
}

// 两条一模一样的规则会在同一件事上各发一次通知、各写一条事件，而每张卡上的「近 30 天
// 触发 N 次」都只报一半。重复的告警没有任何合理用途——想多一个渠道就改那条规则——所以
// 这一条是硬拒，不像流水那样是个可以越过的提问。
func TestAlertServiceRefusesADuplicateRule(t *testing.T) {
	svc, alerts, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	rule := domain.AlertRule{
		PortfolioID: pid, Name: "跌破 150", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	}
	if _, err := svc.CreateRule(ctx, testUserID, rule); err != nil {
		t.Fatalf("first CreateRule: %v", err)
	}

	// 换个名字、换个渠道、换个冷却——盯的是同一件事、同一个阈值，所以还是同一条告警。
	second := rule
	second.Name = "苹果跌了"
	second.Channels = []string{"inapp", "email"}
	second.CooldownMinutes = 5
	_, err := svc.CreateRule(ctx, testUserID, second)
	if !errors.Is(err, ErrDuplicateAlertRule) {
		t.Fatalf("second CreateRule: %v, want ErrDuplicateAlertRule", err)
	}
	// 拒绝的话要指出已有的那条叫什么，否则用户不知道去哪里找它。
	if !strings.Contains(err.Error(), "跌破 150") {
		t.Fatalf("error does not name the existing rule: %v", err)
	}
	if len(alerts.rules) != 1 {
		t.Fatalf("rules = %d, want the duplicate refused", len(alerts.rules))
	}
}

// 阈值不同就是不同的告警——「跌破 150」和「跌破 120」是两件事。
func TestAlertServiceAllowsADifferentThreshold(t *testing.T) {
	svc, _, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	rule := domain.AlertRule{
		PortfolioID: pid, Name: "跌破 150", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	}
	if _, err := svc.CreateRule(ctx, testUserID, rule); err != nil {
		t.Fatalf("first CreateRule: %v", err)
	}
	rule.Threshold = 120
	rule.Name = "跌破 120"
	if _, err := svc.CreateRule(ctx, testUserID, rule); err != nil {
		t.Fatalf("a different threshold was refused: %v", err)
	}
}

// 改一条规则不能被它自己拦住——只改个名字必须能保存。
func TestAlertServiceUpdateIsNotBlockedByItself(t *testing.T) {
	svc, _, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	rule := domain.AlertRule{
		PortfolioID: pid, Name: "跌破 150", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	}
	id, err := svc.CreateRule(ctx, testUserID, rule)
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	rule.Name = "苹果 150"
	if err := svc.UpdateRule(ctx, testUserID, id, rule); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
}

// 把一条规则改成另一条的副本，和建两条一样会让通知发两遍。
func TestAlertServiceUpdateRefusesTurningARuleIntoACopy(t *testing.T) {
	svc, _, _, _, pRepo := newAlertServiceForTest()
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	first := domain.AlertRule{
		PortfolioID: pid, Name: "跌破 150", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL", Enabled: true,
	}
	if _, err := svc.CreateRule(ctx, testUserID, first); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	second := first
	second.Threshold = 120
	second.Name = "跌破 120"
	id, err := svc.CreateRule(ctx, testUserID, second)
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	second.Threshold = 150
	if err := svc.UpdateRule(ctx, testUserID, id, second); !errors.Is(err, ErrDuplicateAlertRule) {
		t.Fatalf("UpdateRule: %v, want ErrDuplicateAlertRule", err)
	}
}
