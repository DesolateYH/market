package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeLookThrough struct {
	result domain.LookThroughResult
	err    error
	asked  string
}

func (f *fakeLookThrough) LookThrough(_ context.Context, _, portfolioID string) (domain.LookThroughResult, error) {
	f.asked = portfolioID
	return f.result, f.err
}

type fakeClassifier struct {
	industries map[string]domain.StockIndustry
	reasons    map[string]string
	askedFor   []string
	calls      int
}

func (f *fakeClassifier) StockIndustries(_ context.Context, codes []string, _ time.Duration) (map[string]domain.StockIndustry, map[string]string) {
	f.calls++
	f.askedFor = append(f.askedFor, codes...)
	return f.industries, f.reasons
}

func industryServiceFixture() (*IndustryMixService, *fakeLookThrough, *fakeClassifier) {
	look := &fakeLookThrough{result: domain.LookThroughResult{
		TotalAmount:   15000,
		CoveredAmount: 10000,
		Stocks: []domain.LookThroughStock{
			{StockCode: "600519", StockName: "贵州茅台", Amount: 1000, ViaFunds: []string{"005827"}},
			{StockCode: "300750", StockName: "宁德时代", Amount: 1200, ViaFunds: []string{"005827"}},
		},
		UncoveredFunds: []domain.UncoveredFund{
			{Code: "510300", Name: "沪深300ETF", Amount: 5000, Reason: "上游没有持仓披露"},
		},
	}}
	classifier := &fakeClassifier{
		industries: map[string]domain.StockIndustry{
			"600519": {Code: "600519", Industry: "白酒Ⅱ"},
			"300750": {Code: "300750", Industry: "电池"},
		},
		reasons: map[string]string{"510300": "该代码没有所属行业板块：510300"},
	}
	return NewIndustryMixService(look, classifier), look, classifier
}

func TestIndustryMixClassifiesEveryCodeTheLookThroughSurfaced(t *testing.T) {
	svc, look, classifier := industryServiceFixture()

	mix, err := svc.IndustryMix(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("IndustryMix: %v", err)
	}
	if look.asked != "p1" {
		t.Fatalf("looked through %q", look.asked)
	}
	// The codes it could not see into matter as much as the ones it could: a
	// stock held outright arrives as an "uncovered fund" and is classified on
	// its own code.
	asked := map[string]bool{}
	for _, code := range classifier.askedFor {
		asked[code] = true
	}
	for _, want := range []string{"600519", "300750", "510300"} {
		if !asked[want] {
			t.Fatalf("%s was never classified; asked for %v", want, classifier.askedFor)
		}
	}
	if len(mix.Slices) != 2 {
		t.Fatalf("slices = %+v", mix.Slices)
	}
}

// One request per distinct code. The same stock sits in several funds' top ten,
// and asking once per appearance turns a ten-fund book into a hundred lookups.
func TestIndustryMixAsksAboutEachCodeOnce(t *testing.T) {
	look := &fakeLookThrough{result: domain.LookThroughResult{
		TotalAmount:   1000,
		CoveredAmount: 1000,
		Stocks: []domain.LookThroughStock{
			{StockCode: "600519", Amount: 500, ViaFunds: []string{"a", "b"}},
		},
		UncoveredFunds: []domain.UncoveredFund{{Code: "600519", Amount: 100, Reason: "x"}},
	}}
	classifier := &fakeClassifier{industries: map[string]domain.StockIndustry{}, reasons: map[string]string{}}
	svc := NewIndustryMixService(look, classifier)

	if _, err := svc.IndustryMix(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("IndustryMix: %v", err)
	}
	if len(classifier.askedFor) != 1 {
		t.Fatalf("asked for %v, want one lookup per distinct code", classifier.askedFor)
	}
}

// A portfolio that does not exist is a 404, not an empty mix — an empty chart
// reads as "you hold nothing".
func TestIndustryMixPropagatesAMissingPortfolio(t *testing.T) {
	svc := NewIndustryMixService(&fakeLookThrough{err: repository.ErrNotFound}, &fakeClassifier{})

	if _, err := svc.IndustryMix(context.Background(), "u1", "missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// Nothing to look through means nothing to classify: no upstream call at all,
// rather than one that asks about an empty list.
func TestIndustryMixSkipsTheUpstreamForAnEmptyPortfolio(t *testing.T) {
	classifier := &fakeClassifier{}
	svc := NewIndustryMixService(&fakeLookThrough{result: domain.LookThroughResult{}}, classifier)

	mix, err := svc.IndustryMix(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("IndustryMix: %v", err)
	}
	if classifier.calls != 0 {
		t.Fatalf("classifier called %d times for an empty portfolio", classifier.calls)
	}
	if len(mix.Slices) != 0 {
		t.Fatalf("slices = %+v", mix.Slices)
	}
}

// The analysis pipeline already holds a look-through in hand; making it ask for
// one again would double every upstream disclosure fetch on the slowest path in
// the app.
func TestMixFromReusesALookThroughAlreadyInHand(t *testing.T) {
	_, look, classifier := industryServiceFixture()
	svc := NewIndustryMixService(look, classifier)

	mix := svc.MixFrom(context.Background(), look.result)

	if look.asked != "" {
		t.Fatalf("MixFrom re-ran the look-through for %q", look.asked)
	}
	if len(mix.Slices) != 2 {
		t.Fatalf("slices = %+v", mix.Slices)
	}
}
