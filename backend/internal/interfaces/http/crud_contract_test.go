package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

func do(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func watchlistRouter(t *testing.T, uc *fakeWatchlistUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{WatchlistHandler: NewWatchlistHandler(uc), AllowedOrigins: []string{"*"}})
}

func scheduleRouter(t *testing.T, uc *fakeScheduleUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{ScheduleHandler: NewScheduleHandler(uc, nil), AllowedOrigins: []string{"*"}})
}

func TestWatchlistGetReturnsTheListWithItsItems(t *testing.T) {
	rec := do(t, watchlistRouter(t, &fakeWatchlistUC{}), http.MethodGet, "/api/watchlists/w1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got domain.Watchlist
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// The note is the only thing the user typed here; dropping it would lose it.
	if len(got.Items) != 1 || got.Items[0].Code != "600519" || got.Items[0].Note != "等回调" {
		t.Fatalf("items = %+v", got.Items)
	}
}

func TestWatchlistCRUDMapsAMissingListTo404(t *testing.T) {
	for _, tc := range []struct{ method, body string }{
		{http.MethodGet, ""},
		{http.MethodPut, `{"name":"w","items":[{"code":"AAPL"}]}`},
		{http.MethodDelete, ""},
	} {
		t.Run(tc.method, func(t *testing.T) {
			uc := &fakeWatchlistUC{getErr: repository.ErrNotFound, updateErr: repository.ErrNotFound, deleteErr: repository.ErrNotFound}
			rec := do(t, watchlistRouter(t, uc), tc.method, "/api/watchlists/missing", tc.body)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s status=%d body=%s, want 404", tc.method, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestWatchlistUpdateForwardsTheItemsAndDeleteTheID(t *testing.T) {
	uc := &fakeWatchlistUC{}
	r := watchlistRouter(t, uc)

	rec := do(t, r, http.MethodPut, "/api/watchlists/w1", `{"name":"改名","items":[{"code":"aapl","note":"看多"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.updated.Name != "改名" || len(uc.updated.Items) != 1 || uc.updated.Items[0].Note != "看多" {
		t.Fatalf("update not forwarded: %+v", uc.updated)
	}

	rec = do(t, r, http.MethodDelete, "/api/watchlists/w1", "")
	if rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d", rec.Code)
	}
	if uc.deleted != "w1" {
		t.Fatalf("delete id = %q", uc.deleted)
	}
}

// The caller's own mistake has to come back as a 400, not a 500.
func TestWatchlistUpdateValidationIsA400(t *testing.T) {
	uc := &fakeWatchlistUC{updateErr: domain.ErrInvalidWatchlist}
	rec := do(t, watchlistRouter(t, uc), http.MethodPut, "/api/watchlists/w1", `{"name":"w","items":[{"code":"AAPL"},{"code":"aapl"}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
}

func TestScheduleListAndGet(t *testing.T) {
	uc := &fakeScheduleUC{getResult: domain.ScheduledJob{ID: "s1", Name: "daily", CronExpr: "0 9 * * *"}}
	r := scheduleRouter(t, uc)

	rec := do(t, r, http.MethodGet, "/api/schedules", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d", rec.Code)
	}
	var jobs []domain.ScheduledJob
	if err := json.Unmarshal(rec.Body.Bytes(), &jobs); err != nil || len(jobs) != 1 {
		t.Fatalf("list body=%s err=%v", rec.Body.String(), err)
	}

	rec = do(t, r, http.MethodGet, "/api/schedules/s1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status=%d", rec.Code)
	}
	var job domain.ScheduledJob
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if job.CronExpr != "0 9 * * *" {
		t.Fatalf("cron lost in the response: %+v", job)
	}
}

func TestScheduleCRUDMapsAMissingJobTo404(t *testing.T) {
	for _, tc := range []struct{ method, body string }{
		{http.MethodGet, ""},
		{http.MethodPut, `{"name":"s","kind":"portfolio_analysis","cron_expr":"0 9 * * *","payload":{}}`},
		{http.MethodDelete, ""},
	} {
		t.Run(tc.method, func(t *testing.T) {
			uc := &fakeScheduleUC{getErr: repository.ErrNotFound, updateErr: repository.ErrNotFound, deleteErr: repository.ErrNotFound}
			rec := do(t, scheduleRouter(t, uc), tc.method, "/api/schedules/missing", tc.body)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s status=%d body=%s, want 404", tc.method, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestScheduleUpdateForwardsEveryField(t *testing.T) {
	uc := &fakeScheduleUC{}
	rec := do(t, scheduleRouter(t, uc), http.MethodPut, "/api/schedules/s1",
		`{"name":"每日分析","kind":"portfolio_analysis","cron_expr":"30 8 * * 1-5","payload":{"portfolio_id":"p1"},"enabled":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.updated.Name != "每日分析" || uc.updated.CronExpr != "30 8 * * 1-5" || !uc.updated.Enabled {
		t.Fatalf("update not forwarded: %+v", uc.updated)
	}
	// The payload is opaque JSON; it has to arrive intact or the job loses its target.
	if !bytes.Contains(uc.updated.Payload, []byte("p1")) {
		t.Fatalf("payload lost: %s", uc.updated.Payload)
	}
}

func TestScheduleDeleteIs204(t *testing.T) {
	uc := &fakeScheduleUC{}
	rec := do(t, scheduleRouter(t, uc), http.MethodDelete, "/api/schedules/s1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d, want 204", rec.Code)
	}
	if uc.deleted != "s1" {
		t.Fatalf("delete id = %q", uc.deleted)
	}
}

func TestListBenchmarksOffersTheSelectableIndices(t *testing.T) {
	r := newTestRouter(RouterArgs{
		PerformanceHandler: NewPerformanceHandler(fakePerfUC{}, nil),
		AllowedOrigins:     []string{"*"},
	})
	rec := do(t, r, http.MethodGet, "/api/benchmarks", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var resp struct {
		Benchmarks []domain.Benchmark `json:"benchmarks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Benchmarks) == 0 {
		t.Fatal("no benchmarks offered")
	}
	// The UI puts these straight into a select; a blank label would render empty.
	for _, b := range resp.Benchmarks {
		if b.Code == "" || b.Name == "" {
			t.Fatalf("incomplete benchmark: %+v", b)
		}
	}
}
