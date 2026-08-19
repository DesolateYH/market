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
	// calls counts LookThroughHoldings, which is what the warm-up drives: the
	// point of merging an account's books first is that it is called once.
	calls int
}

func (f *fakeLookThrough) LookThrough(_ context.Context, _, portfolioID string) (domain.LookThroughResult, error) {
	f.asked = portfolioID
	return f.result, f.err
}

func (f *fakeLookThrough) LookThroughHoldings(context.Context, []domain.Holding) domain.LookThroughResult {
	f.calls++
	return f.result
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

type stubMixPortfolios struct {
	portfolios []domain.Portfolio
	err        error
}

func (s stubMixPortfolios) List(context.Context, string) ([]domain.Portfolio, error) {
	return s.portfolios, s.err
}

type recordingHoldingsLookThrough struct {
	result domain.LookThroughResult
	saw    []domain.Holding
	calls  int
}

func (r *recordingHoldingsLookThrough) LookThrough(_ context.Context, _, _ string) (domain.LookThroughResult, error) {
	return r.result, nil
}

func (r *recordingHoldingsLookThrough) LookThroughHoldings(_ context.Context, holdings []domain.Holding) domain.LookThroughResult {
	r.calls++
	r.saw = holdings
	return r.result
}

// The same fund held in two books is one exposure, not two. Looking each book
// through separately and adding the mixes would also mean N disclosure fetches
// where one does, on the page a user opens first.
func TestAccountMixMergesTheBooksIntoOneAggregateBeforeLookingThrough(t *testing.T) {
	look := &recordingHoldingsLookThrough{result: domain.LookThroughResult{TotalAmount: 9000}}
	svc := NewIndustryMixService(look, &fakeClassifier{})
	svc = svc.WithPortfolios(stubMixPortfolios{portfolios: []domain.Portfolio{
		{ID: "p1", Holdings: []domain.Holding{{Code: "005827", Amount: 5000}, {Code: "600519", Amount: 1000}}},
		{ID: "p2", Holdings: []domain.Holding{{Code: "005827", Amount: 3000}}},
	}})

	if _, err := svc.AccountMix(context.Background(), "u1"); err != nil {
		t.Fatalf("AccountMix: %v", err)
	}
	if look.calls != 1 {
		t.Fatalf("looked through %d times, want one pass over the merged book", look.calls)
	}
	byCode := map[string]float64{}
	for _, holding := range look.saw {
		byCode[holding.Code] += holding.Amount
	}
	if len(look.saw) != 2 || byCode["005827"] != 8000 || byCode["600519"] != 1000 {
		t.Fatalf("merged book = %+v", look.saw)
	}
}

// No portfolios means no mix, and no upstream call to find that out.
func TestAccountMixSkipsTheUpstreamForAnEmptyAccount(t *testing.T) {
	look := &recordingHoldingsLookThrough{}
	svc := NewIndustryMixService(look, &fakeClassifier{}).WithPortfolios(stubMixPortfolios{})

	mix, err := svc.AccountMix(context.Background(), "u1")
	if err != nil {
		t.Fatalf("AccountMix: %v", err)
	}
	if look.calls != 0 || len(mix.Slices) != 0 {
		t.Fatalf("calls=%d mix=%+v", look.calls, mix)
	}
}

// Cash is not a holding, and a book of pure cash must not look like a book with
// no holdings that failed to load.
func TestAccountMixIgnoresHoldingsWithNoMoneyInThem(t *testing.T) {
	look := &recordingHoldingsLookThrough{result: domain.LookThroughResult{TotalAmount: 100}}
	svc := NewIndustryMixService(look, &fakeClassifier{}).WithPortfolios(stubMixPortfolios{
		portfolios: []domain.Portfolio{{ID: "p1", CashAmount: 5000, Holdings: []domain.Holding{
			{Code: "005827", Amount: 100},
			{Code: "110022", Amount: 0},
		}}},
	})

	if _, err := svc.AccountMix(context.Background(), "u1"); err != nil {
		t.Fatalf("AccountMix: %v", err)
	}
	if len(look.saw) != 1 || look.saw[0].Code != "005827" {
		t.Fatalf("merged book = %+v", look.saw)
	}
}

// The account mix is "where my money sits", so a retired book's positions do not
// belong in it — and the background warm-up (WarmAll) already works from the live
// books only. While the two disagreed, the codes held solely in an archived book
// were never warmed and AccountMix resolved them cold every time the cache expired.
func TestAccountMixLeavesArchivedBooksOut(t *testing.T) {
	look := &recordingHoldingsLookThrough{result: domain.LookThroughResult{TotalAmount: 5000}}
	svc := NewIndustryMixService(look, &fakeClassifier{}).WithPortfolios(stubMixPortfolios{
		portfolios: []domain.Portfolio{
			{ID: "p1", Holdings: []domain.Holding{{Code: "005827", Amount: 5000}}},
			retiredBook("p2", domain.Holding{Code: "110022", Amount: 3000}),
		},
	})

	if _, err := svc.AccountMix(context.Background(), "u1"); err != nil {
		t.Fatalf("AccountMix: %v", err)
	}
	if len(look.saw) != 1 || look.saw[0].Code != "005827" {
		t.Fatalf("the retired book's position was mixed in: %+v", look.saw)
	}
}

// Every book archived is an empty mix, not the whole account's mix under a
// misleading heading.
func TestAccountMixIsEmptyWhenEveryBookIsRetired(t *testing.T) {
	look := &recordingHoldingsLookThrough{}
	svc := NewIndustryMixService(look, &fakeClassifier{}).WithPortfolios(stubMixPortfolios{
		portfolios: []domain.Portfolio{retiredBook("p1", domain.Holding{Code: "005827", Amount: 5000})},
	})

	mix, err := svc.AccountMix(context.Background(), "u1")
	if err != nil {
		t.Fatalf("AccountMix: %v", err)
	}
	if look.calls != 0 || len(mix.Slices) != 0 {
		t.Fatalf("calls=%d mix=%+v", look.calls, mix)
	}
}
