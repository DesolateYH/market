package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/infrastructure/repository"
)

type fakeSnapshotUC struct {
	result repository.PortfolioSnapshot
	err    error
	gotID  string
	gotUID string
}

func (f *fakeSnapshotUC) RecordPortfolio(_ context.Context, userID, portfolioID string) (repository.PortfolioSnapshot, error) {
	f.gotUID, f.gotID = userID, portfolioID
	return f.result, f.err
}

func TestRecordSnapshotReturnsTheDayItWrote(t *testing.T) {
	uc := &fakeSnapshotUC{result: repository.PortfolioSnapshot{TradeDate: "2026-03-04", TotalValue: 12345.67}}
	r := newTestRouter(RouterArgs{SnapshotHandler: NewSnapshotHandler(uc), AllowedOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/snapshot", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["trade_date"] != "2026-03-04" || resp["total_value"] != 12345.67 {
		t.Fatalf("response = %v", resp)
	}
	if uc.gotID != "p1" {
		t.Fatalf("portfolio id not forwarded: %q", uc.gotID)
	}
	// Another account must not be able to snapshot someone else's portfolio by id.
	if uc.gotUID != "u-test" {
		t.Fatalf("userID not threaded: %q", uc.gotUID)
	}
}

func TestRecordSnapshotMissingPortfolioIs404(t *testing.T) {
	uc := &fakeSnapshotUC{err: repository.ErrNotFound}
	r := newTestRouter(RouterArgs{SnapshotHandler: NewSnapshotHandler(uc), AllowedOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/missing/snapshot", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}
