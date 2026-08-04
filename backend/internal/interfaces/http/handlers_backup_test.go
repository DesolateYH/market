package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type backupAlertUC struct {
	fakeAlertUC
	gotUserID string
}

func (f *backupAlertUC) ListRules(_ context.Context, userID, _ string) ([]domain.AlertRule, error) {
	f.gotUserID = userID
	return []domain.AlertRule{{ID: "a1", Name: "跌破成本", PortfolioID: "p1"}}, nil
}

func newBackupRouter(t *testing.T) (http.Handler, *backupAlertUC) {
	t.Helper()
	alerts := &backupAlertUC{}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(&fakePortfolioMgmt{}, &fakeAnalysisUC{}, &fakeHistory{}),
		WatchlistHandler: NewWatchlistHandler(&fakeWatchlistUC{}),
		AlertHandler:     NewAlertHandler(alerts),
		BackupHandler:    NewBackupHandler(&fakePortfolioMgmt{}, &fakeWatchlistUC{}, alerts, &noTrades{}),
		AllowedOrigins:   []string{"*"},
	})
	return r, alerts
}

func TestBackupExportsEverythingTheUserOwns(t *testing.T) {
	r, alerts := newBackupRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/api/backup", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Version    int                `json:"version"`
		ExportedAt string             `json:"exported_at"`
		Portfolios []domain.Portfolio `json:"portfolios"`
		Watchlists []domain.Watchlist `json:"watchlists"`
		Alerts     []domain.AlertRule `json:"alerts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v (body=%s)", err, rec.Body.String())
	}
	if out.Version != 1 || out.ExportedAt == "" {
		t.Fatalf("missing envelope: %+v", out)
	}
	if len(out.Portfolios) != 1 || out.Portfolios[0].ID != "p1" {
		t.Fatalf("portfolios = %+v", out.Portfolios)
	}
	if len(out.Watchlists) != 1 || out.Watchlists[0].ID != "w1" {
		t.Fatalf("watchlists = %+v", out.Watchlists)
	}
	if len(out.Alerts) != 1 || out.Alerts[0].ID != "a1" {
		t.Fatalf("alerts = %+v", out.Alerts)
	}
	// Scoped to the caller, not to whatever id the client might pass.
	if alerts.gotUserID != "u-test" {
		t.Fatalf("alerts were read for %q, want the session user", alerts.gotUserID)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") {
		t.Fatalf("Content-Disposition = %q, want an attachment", cd)
	}
}

func TestBackupRequiresAuth(t *testing.T) {
	r, _ := newBackupRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/backup", nil)
	req.Header.Set("Authorization", "Bearer nope")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

// noTrades is a ledger with nothing in it, for the tests that are about the other
// three sections. The dependency is required rather than nil-tolerant: a backup
// handler wired without it would silently export no ledger at all.
type noTrades struct{}

func (noTrades) ListByUser(context.Context, string) ([]domain.Trade, error) { return nil, nil }
