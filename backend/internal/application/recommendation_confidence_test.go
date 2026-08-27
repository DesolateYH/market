package application

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// confidenceTestService wires just enough of the service to reach
// validateTargets, with a validator whose quote the test controls.
func confidenceTestService(quote domain.AssetQuote) *RecommendationService {
	return NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{ID: "p1"}},
		Runs:       newFakeRecommendationRepo(),
		Config:     fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"}},
		Validator:  fakeRecommendationValidator{valid: true, quote: quote},
	})
}

func confidenceOf(v int) *int { return &v }

func validateOne(t *testing.T, quote domain.AssetQuote, targets ...domain.RecommendationTarget) ([]domain.RecommendationTarget, []string) {
	t.Helper()
	out, warnings, err := confidenceTestService(quote).validateTargets(
		context.Background(), targets, domain.Portfolio{ID: "p1"}, map[string]bool{},
		domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"},
	)
	if err != nil {
		t.Fatalf("validateTargets: %v", err)
	}
	return out, warnings
}

// Clamped rather than rejected. A model answering 150 has still ranked this
// target above the others, and throwing the position away over a formatting slip
// would cost the user a holding for nothing.
func TestValidateTargetsClampsConfidenceIntoRange(t *testing.T) {
	out, _ := validateOne(t, domain.AssetQuote{Code: "510300", Name: "沪深300ETF"},
		domain.RecommendationTarget{Code: "510300", TargetWeight: 0.2, Confidence: confidenceOf(-5)},
		domain.RecommendationTarget{Code: "510500", TargetWeight: 0.2, Confidence: confidenceOf(150)},
	)
	if len(out) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(out))
	}
	if out[0].Confidence == nil || *out[0].Confidence != 0 {
		t.Fatalf("-5 became %v, want 0", out[0].Confidence)
	}
	if out[1].Confidence == nil || *out[1].Confidence != 100 {
		t.Fatalf("150 became %v, want 100", out[1].Confidence)
	}
}

/*
An absent confidence stays absent, and says so once.

Once rather than per target: a warning on every row would drown the list the
risk rules already write into. But not silently either — this line is how a
prompt regression that stops producing the field becomes visible instead of
leaving the column empty forever.
*/
func TestValidateTargetsLeavesAbsentConfidenceAbsentAndWarnsOnce(t *testing.T) {
	out, warnings := validateOne(t, domain.AssetQuote{Code: "510300", Name: "沪深300ETF"},
		domain.RecommendationTarget{Code: "510300", TargetWeight: 0.2},
		domain.RecommendationTarget{Code: "510500", TargetWeight: 0.2},
	)
	for i, target := range out {
		if target.Confidence != nil {
			t.Fatalf("target %d got confidence %v, want nil", i, *target.Confidence)
		}
	}
	matched := []string{}
	for _, warning := range warnings {
		if strings.Contains(warning, "置信度") {
			matched = append(matched, warning)
		}
	}
	if len(matched) != 1 {
		t.Fatalf("expected exactly one confidence warning, got %d: %q", len(matched), warnings)
	}
	if !strings.Contains(matched[0], "2") {
		t.Fatalf("the warning must say how many: %q", matched[0])
	}
}

// The entry net value comes from the quote the validator already fetched, so
// capturing it costs no extra network call.
func TestValidateTargetsCapturesEntryNavFromTheValidatorQuote(t *testing.T) {
	out, _ := validateOne(t, domain.AssetQuote{
		Code: "510300", Name: "沪深300ETF",
		AccumulatedNetValue: "1.2345", Date: "2026-08-27",
	}, domain.RecommendationTarget{Code: "510300", TargetWeight: 0.2, Confidence: confidenceOf(80)})

	if out[0].EntryNav == nil || *out[0].EntryNav != 1.2345 {
		t.Fatalf("entry_nav = %v, want 1.2345", out[0].EntryNav)
	}
	if out[0].EntryNavDate != "2026-08-27" {
		t.Fatalf("entry_nav_date = %q", out[0].EntryNavDate)
	}
}

// Cumulative net value specifically. Unit net value drops by the dividend on a
// distribution date, so a return computed from it reads a payout as a loss —
// which is why net_value being present is not enough to fill this in.
func TestValidateTargetsIgnoresUnitNetValueForTheEntryPrice(t *testing.T) {
	out, _ := validateOne(t, domain.AssetQuote{
		Code: "510300", Name: "沪深300ETF", NetValue: "1.2", Date: "2026-08-27",
	}, domain.RecommendationTarget{Code: "510300", TargetWeight: 0.2})

	if out[0].EntryNav != nil {
		t.Fatalf("entry_nav = %v, want nil — only the cumulative net value may fill it", *out[0].EntryNav)
	}
}

/*
No cumulative net value means absent, never zero.

A zero would be divided by when the settlement lands and would report a fund it
cannot evaluate as a +∞% triumph. "--" is in here because the market sources
really do return it.
*/
func TestValidateTargetsLeavesEntryNavAbsentWhenTheQuoteHasNoUsableNav(t *testing.T) {
	for _, nav := range []string{"", "--", "0"} {
		out, _ := validateOne(t, domain.AssetQuote{
			Code: "510300", Name: "沪深300ETF", AccumulatedNetValue: nav, Date: "2026-08-27",
		}, domain.RecommendationTarget{Code: "510300", TargetWeight: 0.2})

		if out[0].EntryNav != nil {
			t.Fatalf("accumulated_net_value %q produced entry_nav %v, want nil", nav, *out[0].EntryNav)
		}
		if out[0].EntryNavDate != "" {
			t.Fatalf("accumulated_net_value %q produced a date %q with no nav", nav, out[0].EntryNavDate)
		}
	}
}
