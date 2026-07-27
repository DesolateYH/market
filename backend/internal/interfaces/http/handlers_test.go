package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
)

type fakeQuoteBatch struct {
	quotes map[string]domain.AssetQuote
	failed []string
	got    []string
}

func (f *fakeQuoteBatch) Quotes(_ context.Context, _ string, codes []string) (map[string]domain.AssetQuote, []string) {
	f.got = codes
	return f.quotes, f.failed
}

func TestBatchQuotesSplitsCodesAndReportsFailures(t *testing.T) {
	uc := &fakeQuoteBatch{
		quotes: map[string]domain.AssetQuote{"AAPL": {Code: "AAPL", Name: "Apple"}},
		failed: []string{"BOGUS"},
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
		Quotes map[string]domain.AssetQuote `json:"quotes"`
		Failed []string                     `json:"failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.Quotes["AAPL"].Name != "Apple" || len(body.Failed) != 1 || body.Failed[0] != "BOGUS" {
		t.Fatalf("unexpected body: %+v", body)
	}
}
