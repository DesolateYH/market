package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// A user who creates an alert rule and nothing else got no alerts, ever: rules
// were only evaluated by an analysis run or by a separate evaluate_alerts
// schedule the user also had to create. The rule sat there enabled and silent.
func TestAlertSweepEvaluatesEveryAccountsRules(t *testing.T) {
	svc, alerts, _, dispatcher, portfolios := newAlertServiceForTest()
	// The evaluation re-reads the book from the repository, which in production is
	// the same store the sweep enumerated.
	a := domain.Holding{Code: "A", Amount: 8500, CostAmount: 10000, HoldingGain: -1500}
	b := domain.Holding{Code: "B", Amount: 9000, CostAmount: 10000, HoldingGain: -1000}
	if _, err := portfolios.Create(context.Background(), "u1", domain.Portfolio{Name: "P1", Holdings: []domain.Holding{a}}); err != nil {
		t.Fatalf("seed p1: %v", err)
	}
	if _, err := portfolios.Create(context.Background(), "u2", domain.Portfolio{Name: "P2", Holdings: []domain.Holding{b}}); err != nil {
		t.Fatalf("seed p2: %v", err)
	}
	owned := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, a),
		owned("u2", "p2", 0, b),
	}}
	// A stop-loss on each, both already breached.
	alerts.rules["r1"] = domain.AlertRule{ID: "r1", PortfolioID: "p1", Name: "u1 止损", Metric: domain.MetricHoldingGainPct,
		Comparator: domain.ComparatorLT, Threshold: -12, Code: "A", Enabled: true}
	alerts.rules["r2"] = domain.AlertRule{ID: "r2", PortfolioID: "p2", Name: "u2 止损", Metric: domain.MetricHoldingGainPct,
		Comparator: domain.ComparatorLT, Threshold: -5, Code: "B", Enabled: true}

	n, err := svc.WithAllPortfolios(owned).EvaluateAll(context.Background())
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if n != 2 {
		t.Fatalf("evaluated %d portfolios, want 2", n)
	}
	if len(dispatcher.dispatched) != 2 {
		t.Fatalf("expected both accounts notified, got %d", len(dispatcher.dispatched))
	}
}

func TestAlertSweepSkipsPortfoliosWithNoEnabledRules(t *testing.T) {
	svc, alerts, _, _, _ := newAlertServiceForTest()
	alerts.rules = map[string]domain.AlertRule{}
	quotes := &countingQuoteRefresher{}
	owned := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "A", Amount: 100}),
	}}

	n, err := svc.WithAllPortfolios(owned).WithQuoteRefresher(quotes).EvaluateAll(context.Background())
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if n != 0 {
		t.Fatalf("a portfolio with no rules should not be evaluated, got %d", n)
	}
	// And must not cost an upstream fetch either.
	if quotes.calls != 0 {
		t.Fatalf("refreshed quotes for a portfolio with no rules (%d calls)", quotes.calls)
	}
}

func TestAlertSweepRefreshesQuotesInOneBatchPerPortfolio(t *testing.T) {
	svc, alerts, _, _, _ := newAlertServiceForTest()
	alerts.rules["r1"] = domain.AlertRule{ID: "r1", PortfolioID: "p1", Name: "涨跌", Metric: domain.MetricPortfolioPricePct,
		Comparator: domain.ComparatorLT, Threshold: -3, Enabled: true}
	quotes := &countingQuoteRefresher{}
	owned := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0,
			domain.Holding{Code: "A", Amount: 100},
			domain.Holding{Code: "B", Amount: 200},
			domain.Holding{Code: "C", Amount: 300}),
	}}

	if _, err := svc.WithAllPortfolios(owned).WithQuoteRefresher(quotes).EvaluateAll(context.Background()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if quotes.calls != 1 {
		t.Fatalf("expected one batch for the portfolio, got %d", quotes.calls)
	}
	if len(quotes.lastCodes) != 3 {
		t.Fatalf("the batch should carry every code: %v", quotes.lastCodes)
	}
}

func TestAlertSweepKeepsGoingWhenOnePortfolioFails(t *testing.T) {
	svc, alerts, prices, _, _ := newAlertServiceForTest()
	alerts.rules["r1"] = domain.AlertRule{ID: "r1", PortfolioID: "p1", Name: "a", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 1, Code: "A", Enabled: true}
	alerts.rules["r2"] = domain.AlertRule{ID: "r2", PortfolioID: "p2", Name: "b", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 1, Code: "B", Enabled: true}
	prices.err = errors.New("cache unavailable")
	owned := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "A", Amount: 100}),
		owned("u1", "p2", 0, domain.Holding{Code: "B", Amount: 100}),
	}}

	n, err := svc.WithAllPortfolios(owned).EvaluateAll(context.Background())
	if err != nil {
		t.Fatalf("one bad portfolio must not abort the sweep: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected both attempted, got %d", n)
	}
}

func TestAlertSweepIsANoOpWithoutAPortfolioSource(t *testing.T) {
	svc, _, _, _, _ := newAlertServiceForTest()
	n, err := svc.EvaluateAll(context.Background())
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected a no-op, got %d", n)
	}
}

func TestAlertSweepStopsOnCancellation(t *testing.T) {
	svc, alerts, _, _, _ := newAlertServiceForTest()
	alerts.rules["r1"] = domain.AlertRule{ID: "r1", PortfolioID: "p1", Name: "a", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 1, Code: "A", Enabled: true}
	owned := &fakeOwnedPortfolios{items: []repository.OwnedPortfolio{
		owned("u1", "p1", 0, domain.Holding{Code: "A", Amount: 100}),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.WithAllPortfolios(owned).EvaluateAll(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

type countingQuoteRefresher struct {
	calls     int
	lastCodes []string
}

func (c *countingQuoteRefresher) Quotes(_ context.Context, _ string, codes []string) (map[string]domain.AssetQuote, []string) {
	c.calls++
	c.lastCodes = codes
	return map[string]domain.AssetQuote{}, nil
}
