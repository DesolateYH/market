package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// The preview writes nothing on purpose: it replaces numbers the user typed in, so
// they see the before and after — and what could not be priced — first.
func TestMarkToMarketPreviewIsReadOnly(t *testing.T) {
	uc := &fakeTradeUseCase{markView: application.MarkToMarketView{
		Suggestions: []domain.MarkSuggestion{{
			Code: "110022", Name: "易方达消费", CurrentAmount: 10000, Shares: 5000,
			Basis:  domain.PriceBasis{Price: 2.2, Label: "净值", Date: "2026-08-19"},
			Amount: 11000, Delta: 1000,
		}},
		Skipped:  []domain.MarkSkip{{Code: "005827", Reason: "流水里没有这个标的，算不出持有份额"}},
		AsOfNote: "按2026-08-19的净值",
		Changed:  1,
	}}
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/mark-to-market", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.markApplied {
		t.Fatal("a GET applied the change")
	}
	var view application.MarkToMarketView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(view.Suggestions) != 1 || view.Suggestions[0].Amount != 11000 {
		t.Fatalf("suggestions = %+v", view.Suggestions)
	}
	// Both halves have to survive the wire: a preview listing only what it can do
	// leaves the reader thinking the rest was already current.
	if len(view.Skipped) != 1 || view.Skipped[0].Reason == "" {
		t.Fatalf("skipped = %+v", view.Skipped)
	}
	// And the price behind the numbers, which is what the reader checks first.
	if view.AsOfNote != "按2026-08-19的净值" {
		t.Fatalf("as-of note = %q", view.AsOfNote)
	}
	if view.Suggestions[0].Basis.Label != "净值" {
		t.Fatalf("basis = %+v", view.Suggestions[0].Basis)
	}
}

func TestApplyMarkToMarketReportsWhatItChanged(t *testing.T) {
	uc := &fakeTradeUseCase{markResult: application.MarkToMarketResult{
		Applied: 1,
		Changes: []domain.MarkSuggestion{{Code: "110022", CurrentAmount: 10000, Amount: 11000, Delta: 1000}},
		Skipped: []domain.MarkSkip{{Code: "005827", Reason: "这次取不到行情"}},
	}}
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/mark-to-market", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !uc.markApplied || uc.portfolio != "p1" {
		t.Fatalf("applied=%v portfolio=%q", uc.markApplied, uc.portfolio)
	}
	var result application.MarkToMarketResult
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Applied != 1 || len(result.Changes) != 1 {
		t.Fatalf("result = %+v", result)
	}
	// What it left alone is part of the answer, not an omission.
	if len(result.Skipped) != 1 {
		t.Fatalf("skipped = %+v", result.Skipped)
	}
}

func TestMarkToMarketIs404ForAnUnknownPortfolio(t *testing.T) {
	uc := &fakeTradeUseCase{markErr: application.ErrPortfolioNotFound}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := httptest.NewRecorder()
		tradeRouter(uc).ServeHTTP(rec, httptest.NewRequest(method, "/api/portfolios/nope/mark-to-market", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d, want 404", method, rec.Code)
		}
	}
}
