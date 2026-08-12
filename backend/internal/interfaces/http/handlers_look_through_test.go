package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeLookThroughUC struct {
	result      domain.LookThroughResult
	err         error
	gotUserID   string
	gotPortfoli string
}

func (f *fakeLookThroughUC) LookThrough(_ context.Context, userID, portfolioID string) (domain.LookThroughResult, error) {
	f.gotUserID, f.gotPortfoli = userID, portfolioID
	return f.result, f.err
}

func lookThroughRouter(t *testing.T, uc *fakeLookThroughUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		LookThroughHandler: NewLookThroughHandler(uc),
		AllowedOrigins:     []string{"*"},
	})
}

func TestLookThroughHandlerReturnsTheResult(t *testing.T) {
	uc := &fakeLookThroughUC{result: domain.LookThroughResult{
		TotalAmount:         20000,
		CoveredAmount:       20000,
		WeightedCoveragePct: 62.5,
		OldestReportDate:    "2026-06-30",
		Stocks: []domain.LookThroughStock{
			{StockCode: "600519", StockName: "贵州茅台", Amount: 1800, WeightPct: 9, ViaFunds: []string{"110022", "005827"}},
		},
		Findings: []domain.XRayFinding{{Rule: "fund_overlap", Severity: domain.XRaySeverityWarning, Title: "重叠"}},
	}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/look-through", nil)
	lookThroughRouter(t, uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body domain.LookThroughResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if body.WeightedCoveragePct != 62.5 {
		t.Fatalf("覆盖率期望 62.5，得到 %.2f", body.WeightedCoveragePct)
	}
	if len(body.Stocks) != 1 || body.Stocks[0].StockCode != "600519" {
		t.Fatalf("穿透个股未原样返回: %+v", body.Stocks)
	}
	if uc.gotPortfoli != "p1" {
		t.Fatalf("组合 id 未传下去，得到 %q", uc.gotPortfoli)
	}
	if uc.gotUserID == "" {
		t.Fatal("账号 id 未传下去，穿透会跨账号读到别人的组合")
	}
}

func TestLookThroughHandlerReturns404ForAMissingPortfolio(t *testing.T) {
	uc := &fakeLookThroughUC{err: repository.ErrNotFound}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/gone/look-through", nil)
	lookThroughRouter(t, uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("期望 404，得到 %d", rec.Code)
	}
}

// Nothing to see through is an answer, not a failure. A 500 here would read as
// "the feature is broken" when the truth is "these funds do not disclose", and
// the reasons the response carries are exactly what the reader needs.
func TestLookThroughHandlerAnswers200WhenNothingCouldBeSeenThrough(t *testing.T) {
	uc := &fakeLookThroughUC{result: domain.LookThroughResult{
		TotalAmount: 10000,
		UncoveredFunds: []domain.UncoveredFund{
			{Code: "999999", Amount: 10000, Reason: "上游返回 404"},
		},
	}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/look-through", nil)
	lookThroughRouter(t, uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body domain.LookThroughResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if len(body.UncoveredFunds) != 1 || body.UncoveredFunds[0].Reason == "" {
		t.Fatalf("未覆盖原因必须回给前端: %+v", body.UncoveredFunds)
	}
}
