package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type restorePortfolioUC struct {
	fakePortfolioMgmt
	created []application.CreatePortfolioCommand
}

func (f *restorePortfolioUC) Create(_ context.Context, _ string, cmd application.CreatePortfolioCommand) (string, error) {
	f.created = append(f.created, cmd)
	return "new-p", nil
}

type restoreWatchlistUC struct {
	fakeWatchlistUC
	created []application.WatchlistCommand
}

func (f *restoreWatchlistUC) Create(_ context.Context, _ string, cmd application.WatchlistCommand) (string, error) {
	f.created = append(f.created, cmd)
	return "new-w", nil
}

type restoreAlertUC struct {
	fakeAlertUC
	created []domain.AlertRule
}

func (f *restoreAlertUC) CreateRule(_ context.Context, _ string, rule domain.AlertRule) (string, error) {
	f.created = append(f.created, rule)
	return "new-a", nil
}

func postRestore(t *testing.T, body any) (*httptest.ResponseRecorder, *restorePortfolioUC, *restoreWatchlistUC, *restoreAlertUC) {
	t.Helper()
	p, w, a := &restorePortfolioUC{}, &restoreWatchlistUC{}, &restoreAlertUC{}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(&fakePortfolioMgmt{}, &fakeAnalysisUC{}, &fakeHistory{}),
		BackupHandler:    NewBackupHandler(p, w, a, &noTrades{}),
		RestoreHandler:   NewRestoreHandler(p, w, a, &discardTrades{}),
		AllowedOrigins:   []string{"*"},
	})
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec, p, w, a
}

func TestRestoreRecreatesEverythingAndRemapsAlerts(t *testing.T) {
	rec, portfolios, watchlists, alerts := postRestore(t, map[string]any{
		"version": 1,
		"portfolios": []map[string]any{{
			"id": "old-p", "name": "核心", "cash_amount": 100, "risk_profile": "balanced",
			"holdings": []map[string]any{{"code": "600519", "name": "贵州茅台", "amount": 1000}},
		}},
		"watchlists": []map[string]any{{
			"id": "old-w", "name": "关注", "items": []map[string]any{{"code": "AAPL", "note": "n"}},
		}},
		"alerts": []map[string]any{{
			"id": "old-a", "portfolio_id": "old-p", "name": "跌破", "metric": "holding_price_abs",
			"comparator": "lt", "threshold": 10, "code": "600519", "channels": []string{"inapp"},
		}},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Portfolios int      `json:"portfolios"`
		Watchlists int      `json:"watchlists"`
		Alerts     int      `json:"alerts"`
		Skipped    []string `json:"skipped"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Portfolios != 1 || out.Watchlists != 1 || out.Alerts != 1 {
		t.Fatalf("counts = %+v body=%s", out, rec.Body.String())
	}
	if len(portfolios.created) != 1 || portfolios.created[0].Name != "核心" {
		t.Fatalf("portfolio create = %+v", portfolios.created)
	}
	if len(watchlists.created) != 1 || watchlists.created[0].Items[0].Code != "AAPL" {
		t.Fatalf("watchlist create = %+v", watchlists.created)
	}
	// The rule must follow the portfolio to its NEW id, or it points at nothing.
	if len(alerts.created) != 1 || alerts.created[0].PortfolioID != "new-p" {
		t.Fatalf("alert create = %+v", alerts.created)
	}
}

func TestRestoreSkipsAnAlertWhosePortfolioIsMissing(t *testing.T) {
	rec, _, _, alerts := postRestore(t, map[string]any{
		"version": 1,
		"alerts": []map[string]any{{
			"id": "old-a", "portfolio_id": "vanished", "name": "孤儿规则", "metric": "holding_price_abs",
		}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(alerts.created) != 0 {
		t.Fatalf("an alert with no portfolio should be skipped, got %+v", alerts.created)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("孤儿规则")) {
		t.Fatalf("the skipped rule should be reported: %s", rec.Body.String())
	}
}

func TestRestoreRejectsAnUnknownVersion(t *testing.T) {
	rec, portfolios, _, _ := postRestore(t, map[string]any{
		"version":    99,
		"portfolios": []map[string]any{{"name": "X", "risk_profile": "balanced"}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	if len(portfolios.created) != 0 {
		t.Fatal("nothing should be written for a file we cannot read")
	}
}

// discardTrades accepts and drops rows; the restore tests here assert on the other
// three sections.
type discardTrades struct{}

func (discardTrades) Create(context.Context, string, string, application.TradeCommand) (string, error) {
	return "t", nil
}
