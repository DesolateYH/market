package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakePositionChanges struct {
	view    application.PositionChangesView
	err     error
	gotRng  string
	gotID   string
	gotUser string
}

func (f *fakePositionChanges) Changes(_ context.Context, userID, portfolioID, rng string) (application.PositionChangesView, error) {
	f.gotUser, f.gotID, f.gotRng = userID, portfolioID, rng
	return f.view, f.err
}

func changesRouter(t *testing.T, uc *fakePositionChanges) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase:      settingsTestPortfolioUseCase{},
		SettingsUseCase:       &fakeSettings{},
		PositionChangeHandler: NewPositionChangeHandler(uc),
		AllowedOrigins:        []string{"*"},
	})
}

func getChanges(t *testing.T, uc *fakePositionChanges, url string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	changesRouter(t, uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	return rec
}

func TestPositionChangesRouteCarriesTheWindowAndTheBook(t *testing.T) {
	uc := &fakePositionChanges{}
	rec := getChanges(t, uc, "/api/portfolios/p1/changes?range=7d")

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.gotID != "p1" || uc.gotRng != "7d" {
		t.Fatalf("id=%q range=%q", uc.gotID, uc.gotRng)
	}
}

// The client maps over the list; null would crash it. Same rule as every other
// list-bearing response in this app.
func TestPositionChangesRouteAnswersAnArrayWithNoChanges(t *testing.T) {
	uc := &fakePositionChanges{view: application.PositionChangesView{
		PositionChanges: domain.PositionChanges{Changes: []domain.PositionChange{}},
	}}
	rec := getChanges(t, uc, "/api/portfolios/p1/changes")

	var body struct {
		Changes []domain.PositionChange `json:"changes"`
		Note    string                  `json:"note"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.Changes == nil {
		t.Fatalf("changes serialized as null: %s", rec.Body.String())
	}
}

// The note is what separates "nothing moved" from "not enough history", so it has
// to survive the boundary.
func TestPositionChangesRouteCarriesTheNote(t *testing.T) {
	uc := &fakePositionChanges{view: application.PositionChangesView{
		Note:            "这段时间内只有不到两天的市值记录，无法比较。",
		PositionChanges: domain.PositionChanges{Changes: []domain.PositionChange{}},
	}}
	rec := getChanges(t, uc, "/api/portfolios/p1/changes")

	if !strings.Contains(rec.Body.String(), "不到两天") {
		t.Fatalf("the note did not travel: %s", rec.Body.String())
	}
}

func TestPositionChangesRouteReportsAFailure(t *testing.T) {
	rec := getChanges(t, &fakePositionChanges{err: errors.New("db down")}, "/api/portfolios/p1/changes")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d, want 500", rec.Code)
	}
}
