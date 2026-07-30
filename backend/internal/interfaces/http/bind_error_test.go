package httpapi

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// A malformed body was answered with the Go decoder's own message, e.g.
// "json: cannot unmarshal number 1e400 into Go struct field
// portfolioPayload.holdings.amount of type float64" — English, and naming the
// server's struct fields and types.
func TestMalformedJSONDoesNotLeakTheDecoderMessage(t *testing.T) {
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{}, &fakeHistory{})

	for name, body := range map[string]string{
		"number out of range": `{"name":"x","cash_amount":1e400,"holdings":[]}`,
		"wrong type":          `{"name":"x","cash_amount":"lots","holdings":[]}`,
		"truncated":           `{"name":"x",`,
		"array instead":       `[1,2,3]`,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/portfolios", bytes.NewReader([]byte(body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			got := rec.Body.String()
			for _, leak := range []string{"json:", "Go struct field", "float64", "portfolioPayload", "unmarshal", "cannot"} {
				if strings.Contains(got, leak) {
					t.Fatalf("response leaks %q: %s", leak, got)
				}
			}
			if !strings.Contains(got, "请求") {
				t.Fatalf("expected a Chinese explanation, got: %s", got)
			}
		})
	}
}

// A well-formed body that fails domain validation must still explain itself —
// those messages name the field and the limit and are meant to be read.
func TestDomainValidationMessagesStillReachTheClient(t *testing.T) {
	mgmt := &fakePortfolioMgmt{createErr: fmt.Errorf("%w：金额必须为正数", domain.ErrInvalidHolding)}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios",
		bytes.NewReader([]byte(`{"name":"x","holdings":[{"code":"AAPL","amount":-5}]}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "金额") {
		t.Fatalf("the validation message was lost: %s", rec.Body.String())
	}
}
