package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeIndustryMixUseCase struct {
	mix    domain.IndustryMix
	err    error
	asked  string
	userID string
}

func (f *fakeIndustryMixUseCase) IndustryMix(_ context.Context, userID, portfolioID string) (domain.IndustryMix, error) {
	f.asked = portfolioID
	f.userID = userID
	return f.mix, f.err
}

func (f *fakeIndustryMixUseCase) AccountMix(_ context.Context, userID string) (domain.IndustryMix, error) {
	f.userID = userID
	f.asked = "" // account-wide: no portfolio in the path
	return f.mix, f.err
}

func industryMixRouter(uc *fakeIndustryMixUseCase) http.Handler {
	return newTestRouter(RouterArgs{
		IndustryMixHandler: NewIndustryMixHandler(uc),
		AllowedOrigins:     []string{"*"},
	})
}

func TestIndustryMixHandlerReturnsTheSlicesAndWhatIsLeftOut(t *testing.T) {
	uc := &fakeIndustryMixUseCase{mix: domain.IndustryMix{
		TotalAmount:      15000,
		ClassifiedAmount: 7000,
		Slices: []domain.IndustrySlice{
			{Industry: "白酒Ⅱ", Amount: 5800, WeightPct: 38.67, ViaCodes: []string{"600519", "000858"}},
		},
		Uncategorized: []domain.UncategorizedAmount{
			{Code: "005827", Name: "基金未披露部分", Amount: 7000, Reason: "基金只披露十大重仓"},
		},
		Caveats: []string{"占比的分母是全部持仓金额（不含现金）"},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/industry-mix", nil)
	rec := httptest.NewRecorder()
	industryMixRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.asked != "p1" {
		t.Fatalf("asked about %q", uc.asked)
	}
	var body struct {
		TotalAmount float64 `json:"total_amount"`
		Slices      []struct {
			Industry  string   `json:"industry"`
			WeightPct float64  `json:"weight_pct"`
			ViaCodes  []string `json:"via_codes"`
		} `json:"slices"`
		Uncategorized []struct {
			Amount float64 `json:"amount"`
			Reason string  `json:"reason"`
		} `json:"uncategorized"`
		Caveats []string `json:"caveats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if len(body.Slices) != 1 || body.Slices[0].Industry != "白酒Ⅱ" || len(body.Slices[0].ViaCodes) != 2 {
		t.Fatalf("slices = %+v", body.Slices)
	}
	// The money left out travels with the slices; a response carrying only the
	// slices would be read as the whole portfolio.
	if len(body.Uncategorized) != 1 || body.Uncategorized[0].Reason == "" {
		t.Fatalf("uncategorized = %+v", body.Uncategorized)
	}
	if len(body.Caveats) == 0 {
		t.Fatal("the denominator has to travel with the numbers")
	}
}

func TestIndustryMixHandlerIs404ForAnUnknownPortfolio(t *testing.T) {
	uc := &fakeIndustryMixUseCase{err: repository.ErrNotFound}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/missing/industry-mix", nil)
	rec := httptest.NewRecorder()
	industryMixRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want 404", rec.Code, rec.Body.String())
	}
}

// The account-wide mix answers the question a single book cannot: the same fund
// held in two portfolios is one exposure, and only this view adds it up.
func TestIndustryMixHandlerServesTheWholeAccount(t *testing.T) {
	uc := &fakeIndustryMixUseCase{mix: domain.IndustryMix{
		TotalAmount: 20000,
		Slices:      []domain.IndustrySlice{{Industry: "白酒Ⅱ", Amount: 6000, WeightPct: 30}},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/industry-mix", nil)
	rec := httptest.NewRecorder()
	industryMixRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.asked != "" {
		t.Fatalf("the account view must not be scoped to a portfolio, got %q", uc.asked)
	}
	if !strings.Contains(rec.Body.String(), "白酒") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// null is not an empty list. The client maps over these three arrays without
// guarding, so a mix serialized from a zero-valued struct crashes the card
// rather than rendering an empty one.
func TestIndustryMixHandlerNeverSerializesNullArrays(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
	}{
		{"portfolio", "/api/portfolios/p1/industry-mix"},
		{"account", "/api/industry-mix"},
	} {
		rec := httptest.NewRecorder()
		industryMixRouter(&fakeIndustryMixUseCase{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d", tc.name, rec.Code)
		}
		for _, field := range []string{`"slices":null`, `"uncategorized":null`, `"findings":null`} {
			if strings.Contains(rec.Body.String(), field) {
				t.Fatalf("%s: %s in %s", tc.name, field, rec.Body.String())
			}
		}
	}
}
