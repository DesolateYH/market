package application

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type stubHoldingsLookThrough struct {
	result domain.LookThroughResult
	calls  int
}

func (s *stubHoldingsLookThrough) LookThroughHoldings(context.Context, []domain.Holding) domain.LookThroughResult {
	s.calls++
	return s.result
}

type stubHoldingsIndustryMix struct {
	mix   domain.IndustryMix
	calls int
	saw   domain.LookThroughResult
}

func (s *stubHoldingsIndustryMix) MixFrom(_ context.Context, look domain.LookThroughResult) domain.IndustryMix {
	s.calls++
	s.saw = look
	return s.mix
}

func industryAnalysisFixture() (*stubHoldingsLookThrough, *stubHoldingsIndustryMix) {
	look := &stubHoldingsLookThrough{result: domain.LookThroughResult{
		TotalAmount:         10000,
		CoveredAmount:       10000,
		WeightedCoveragePct: 40,
		Stocks: []domain.LookThroughStock{
			{StockCode: "600519", StockName: "贵州茅台", Amount: 1000, WeightPct: 10, ViaFunds: []string{"110022"}},
		},
	}}
	mix := &stubHoldingsIndustryMix{mix: domain.IndustryMix{
		TotalAmount:      10000,
		ClassifiedAmount: 1000,
		Slices:           []domain.IndustrySlice{{Industry: "白酒Ⅱ", Amount: 1000, WeightPct: 10, ViaCodes: []string{"600519"}}},
	}}
	return look, mix
}

// The model is given holdings and fund names; without this it will discuss
// sector exposure inferred from those names. The mix is the deterministic
// version of the same claim.
func TestAnalyzeCarriesTheIndustryMixIntoTheReportInput(t *testing.T) {
	look, mix := industryAnalysisFixture()
	service := NewPortfolioService(PortfolioServiceArgs{
		MarketDataProvider: stubQuoteProvider{},
		AIAnalyzer:         &stubStandardAnalyzer{report: "报告"},
		LookThrough:        look,
		IndustryMix:        mix,
	})

	analysis, err := service.AnalyzePortfolio(context.Background(), debateCommand(""))
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if analysis.IndustryMix == nil || len(analysis.IndustryMix.Slices) != 1 {
		t.Fatalf("industry mix missing from the analysis: %+v", analysis.IndustryMix)
	}
	// Reusing the look-through already in hand rather than resolving a second one.
	if mix.calls != 1 || mix.saw.TotalAmount != look.result.TotalAmount {
		t.Fatalf("mix built from %+v after %d calls", mix.saw, mix.calls)
	}
	if look.calls != 1 {
		t.Fatalf("look-through resolved %d times", look.calls)
	}
}

// A concentration figure the reader cannot see the denominator of is worse than
// none: the warnings are what the UI and the emailed report already surface.
func TestAnalyzeWarnsAboutHowMuchOfTheBookCouldBeClassified(t *testing.T) {
	look, mix := industryAnalysisFixture()
	service := NewPortfolioService(PortfolioServiceArgs{
		MarketDataProvider: stubQuoteProvider{},
		AIAnalyzer:         &stubStandardAnalyzer{report: "报告"},
		LookThrough:        look,
		IndustryMix:        mix,
	})

	analysis, err := service.AnalyzePortfolio(context.Background(), debateCommand(""))
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	found := false
	for _, warning := range analysis.Warnings {
		if strings.Contains(warning, "行业") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no warning states the classified share: %v", analysis.Warnings)
	}
}

// Without a classifier wired the analysis is exactly what it was before, rather
// than an empty mix that reads as "nothing is in any industry".
func TestAnalyzeOmitsTheIndustryMixWhenThereIsNoClassifier(t *testing.T) {
	look, _ := industryAnalysisFixture()
	service := NewPortfolioService(PortfolioServiceArgs{
		MarketDataProvider: stubQuoteProvider{},
		AIAnalyzer:         &stubStandardAnalyzer{report: "报告"},
		LookThrough:        look,
	})

	analysis, err := service.AnalyzePortfolio(context.Background(), debateCommand(""))
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if analysis.IndustryMix != nil {
		t.Fatalf("expected no mix, got %+v", analysis.IndustryMix)
	}
}
