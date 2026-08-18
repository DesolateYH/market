package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeAlertIndustry struct {
	mix    domain.IndustryMix
	err    error
	called int
}

func (f *fakeAlertIndustry) IndustryMix(_ context.Context, _, _ string) (domain.IndustryMix, error) {
	f.called++
	return f.mix, f.err
}

func industryAlertRule(comparator domain.Comparator, threshold float64) domain.AlertRule {
	return domain.AlertRule{
		ID: "a1", PortfolioID: "p1", Name: "行业集中度",
		Metric: domain.MetricIndustryTopWeightPct, Comparator: comparator,
		Threshold: threshold, Enabled: true,
	}
}

func industryAlertService(industry AlertIndustryPort) *AlertService {
	return NewAlertService(AlertServiceArgs{
		Alerts:        newFakeAlertRepo(),
		Prices:        &fakePriceSource{},
		Notifications: &fakeDispatcher{},
		Portfolios:    newFakePortfolioRepo(),
		Industry:      industry,
	})
}

// The mix can already spot a concentration nobody chose, but nothing watched it:
// a book of five funds that all drifted into the same sector did so silently.
func TestAlertFiresOnIndustryConcentration(t *testing.T) {
	industry := &fakeAlertIndustry{mix: domain.IndustryMix{
		TotalAmount: 10000, ClassifiedAmount: 9000,
		Slices: []domain.IndustrySlice{
			{Industry: "银行Ⅱ", Amount: 3000, WeightPct: 30},
			{Industry: "白酒Ⅱ", Amount: 6000, WeightPct: 60},
		},
	}}
	svc := industryAlertService(industry)

	result, err := svc.evaluateRule(context.Background(), testUserID, industryAlertRule(domain.ComparatorGT, 25))
	if err != nil {
		t.Fatalf("evaluateRule: %v", err)
	}
	if !result.Triggered {
		t.Fatalf("60%% in one industry should trip a 25%% rule: %+v", result)
	}
	if result.Observed != 60 {
		t.Fatalf("observed = %.2f, want 60", result.Observed)
	}
	// The industry has to be named: "行业集中度 60%" leaves the reader to go and
	// look up which industry, and this message lands in an email.
	if !strings.Contains(result.Message, "白酒Ⅱ") {
		t.Fatalf("message does not name the industry: %q", result.Message)
	}
}

// The trap this metric turns on. Weights are over the whole holdings total, so an
// unreachable classifier files every yuan as unclassified and the biggest slice
// reads 0% — the rule would go quiet rather than fail, and a silent alert that
// someone is relying on is worse than no alert.
func TestAlertDoesNotFireQuietlyWhenClassificationCoverageIsLow(t *testing.T) {
	industry := &fakeAlertIndustry{mix: domain.IndustryMix{
		TotalAmount: 10000, ClassifiedAmount: 1000,
		Slices: []domain.IndustrySlice{{Industry: "白酒Ⅱ", Amount: 1000, WeightPct: 10}},
	}}
	svc := industryAlertService(industry)

	result, err := svc.evaluateRule(context.Background(), testUserID, industryAlertRule(domain.ComparatorGT, 25))
	if err != nil {
		t.Fatalf("evaluateRule: %v", err)
	}
	if result.Triggered {
		t.Fatalf("should not fire off 10%% coverage: %+v", result)
	}
	if !strings.Contains(result.Message, "归类") {
		t.Fatalf("the rule has to say it could not judge: %q", result.Message)
	}
}

// A classification that errored is a failed evaluation, not a quiet pass: the
// sweep records the failure so the run summary can show it.
func TestAlertReportsAFailedClassification(t *testing.T) {
	svc := industryAlertService(&fakeAlertIndustry{err: errors.New("upstream down")})

	if _, err := svc.evaluateRule(context.Background(), testUserID, industryAlertRule(domain.ComparatorGT, 25)); err == nil {
		t.Fatal("expected the classification failure to surface")
	}
}

// A deployment with no classifier wired says so, the same way drawdown does,
// rather than leaving the rule silently never firing.
func TestAlertSaysWhenIndustryEvaluationIsNotEnabled(t *testing.T) {
	svc := industryAlertService(nil)

	result, err := svc.evaluateRule(context.Background(), testUserID, industryAlertRule(domain.ComparatorGT, 25))
	if err != nil {
		t.Fatalf("evaluateRule: %v", err)
	}
	if result.Triggered || result.Message == "" {
		t.Fatalf("expected an explained non-trigger: %+v", result)
	}
}
