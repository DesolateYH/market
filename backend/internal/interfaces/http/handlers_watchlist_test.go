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

type fakeWatchlistUC struct {
	created   domain.Watchlist
	updated   application.WatchlistCommand
	updateErr error
	getErr    error
	deleted   string
	deleteErr error
}

func (f *fakeWatchlistUC) Create(_ context.Context, _ string, cmd application.WatchlistCommand) (string, error) {
	f.created = domain.Watchlist{Name: cmd.Name, Items: cmd.Items}
	return "w-id", nil
}
func (f *fakeWatchlistUC) Get(_ context.Context, _, _ string) (domain.Watchlist, error) {
	if f.getErr != nil {
		return domain.Watchlist{}, f.getErr
	}
	return domain.Watchlist{ID: "w1", Name: "W", Items: []domain.WatchlistItem{{Code: "600519", Note: "等回调"}}}, nil
}
func (f *fakeWatchlistUC) List(_ context.Context, _ string) ([]domain.Watchlist, error) {
	return []domain.Watchlist{{ID: "w1", Name: "W"}}, nil
}
func (f *fakeWatchlistUC) Update(_ context.Context, _, _ string, cmd application.WatchlistCommand) error {
	f.updated = cmd
	return f.updateErr
}
func (f *fakeWatchlistUC) Delete(_ context.Context, _, id string) error {
	f.deleted = id
	return f.deleteErr
}

func TestCreateWatchlist(t *testing.T) {
	wuc := &fakeWatchlistUC{}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(&fakePortfolioMgmt{}, &fakeAnalysisUC{}, &fakeHistory{}),
		WatchlistHandler: NewWatchlistHandler(wuc),
		AllowedOrigins:   []string{"*"},
	})

	body, _ := json.Marshal(map[string]any{"name": "Semis", "items": []map[string]any{{"code": "NVDA", "note": "ai"}}})
	req := httptest.NewRequest(http.MethodPost, "/api/watchlists", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if wuc.created.Name != "Semis" || len(wuc.created.Items) != 1 {
		t.Fatalf("create not forwarded: %+v", wuc.created)
	}
}
