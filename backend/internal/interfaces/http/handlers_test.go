package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeQuoteBatch struct {
	quotes  map[string]domain.AssetQuote
	failed  []string
	skipped []string
	got     []string
}

func (f *fakeQuoteBatch) Resolve(_ context.Context, _ string, codes []string) application.QuoteBatch {
	f.got = codes
	return application.QuoteBatch{Quotes: f.quotes, Failed: f.failed, Skipped: f.skipped}
}

// A code left out because the request was over the cap is not a failure: retrying
// leaves it out again. It reaches the browser under its own name so a page over
// the cap can ask for the rest instead of showing them as unpriced holdings.
func TestBatchQuotesSplitsCodesAndReportsFailures(t *testing.T) {
	uc := &fakeQuoteBatch{
		quotes:  map[string]domain.AssetQuote{"AAPL": {Code: "AAPL", Name: "Apple"}},
		failed:  []string{"BOGUS"},
		skipped: []string{"OVERCAP"},
	}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase:  settingsTestPortfolioUseCase{},
		SettingsUseCase:   &fakeSettings{},
		QuoteBatchHandler: NewQuoteBatchHandler(uc),
		AllowedOrigins:    []string{"*"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/assets/quotes?codes=AAPL,BOGUS", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(uc.got) != 2 || uc.got[0] != "AAPL" || uc.got[1] != "BOGUS" {
		t.Fatalf("codes not split: %v", uc.got)
	}
	var body struct {
		Quotes  map[string]domain.AssetQuote `json:"quotes"`
		Failed  []string                     `json:"failed"`
		Skipped []string                     `json:"skipped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.Quotes["AAPL"].Name != "Apple" || len(body.Failed) != 1 || body.Failed[0] != "BOGUS" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if len(body.Skipped) != 1 || body.Skipped[0] != "OVERCAP" {
		t.Fatalf("over-cap codes did not reach the browser: %+v", body)
	}
}
