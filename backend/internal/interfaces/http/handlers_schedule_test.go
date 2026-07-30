package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeScheduleUC struct {
	created   application.CreateScheduleCommand
	createErr error
	getResult domain.ScheduledJob
	getErr    error
	enabled   string
	disabled  string
	deleted   string
	ranNow    chan string
	onRunNow  func(ctx context.Context)
	updated   application.UpdateScheduleCommand
	updateErr error
	deleteErr error
}

func (f *fakeScheduleUC) Create(_ context.Context, _ string, cmd application.CreateScheduleCommand) (string, error) {
	f.created = cmd
	if f.createErr != nil {
		return "", f.createErr
	}
	return "sched-1", nil
}
func (f *fakeScheduleUC) Get(_ context.Context, _, _ string) (domain.ScheduledJob, error) {
	return f.getResult, f.getErr
}
func (f *fakeScheduleUC) List(_ context.Context, _ string) ([]domain.ScheduledJob, error) {
	return []domain.ScheduledJob{{ID: "s1", Name: "daily", Kind: domain.JobKindRunPortfolioAnalysis}}, nil
}
func (f *fakeScheduleUC) Update(_ context.Context, _, _ string, cmd application.UpdateScheduleCommand) error {
	f.updated = cmd
	return f.updateErr
}
func (f *fakeScheduleUC) Enable(_ context.Context, _, id string) error  { f.enabled = id; return nil }
func (f *fakeScheduleUC) Disable(_ context.Context, _, id string) error { f.disabled = id; return nil }
func (f *fakeScheduleUC) Delete(_ context.Context, _, id string) error {
	f.deleted = id
	return f.deleteErr
}
func (f *fakeScheduleUC) RunNow(ctx context.Context, _, id string) error {
	if f.onRunNow != nil {
		f.onRunNow(ctx)
	}
	if f.ranNow != nil {
		f.ranNow <- id
	}
	return nil
}

type fakeJobRunReader struct {
	runs []domain.JobRun
}

func (f *fakeJobRunReader) ListByJob(_ context.Context, _ string, _ int) ([]domain.JobRun, error) {
	return f.runs, nil
}

func newScheduleRouter(t *testing.T, uc *fakeScheduleUC, jr *fakeJobRunReader) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		ScheduleHandler:  NewScheduleHandler(uc, jr),
		AllowedOrigins:   []string{"*"},
	})
}

func TestCreateSchedule(t *testing.T) {
	uc := &fakeScheduleUC{}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	body, _ := json.Marshal(map[string]any{
		"name": "daily", "kind": "run_portfolio_analysis", "cron_expr": "0 16 * * *",
		"payload": map[string]any{"portfolio_id": "p1"}, "enabled": true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/schedules", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.created.Name != "daily" || uc.created.Kind != domain.JobKindRunPortfolioAnalysis || !uc.created.Enabled {
		t.Fatalf("create not forwarded: %+v", uc.created)
	}
}

func TestCreateScheduleInvalidCron(t *testing.T) {
	uc := &fakeScheduleUC{createErr: domain.ErrInvalidSchedule}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	body, _ := json.Marshal(map[string]any{"name": "x", "kind": "run_portfolio_analysis", "cron_expr": "nope", "enabled": true})
	req := httptest.NewRequest(http.MethodPost, "/api/schedules", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid schedule, got %d", rec.Code)
	}
}

func TestEnableDisableSchedule(t *testing.T) {
	uc := &fakeScheduleUC{}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	req := httptest.NewRequest(http.MethodPost, "/api/schedules/s1/enable", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || uc.enabled != "s1" {
		t.Fatalf("enable failed: code=%d enabled=%q", rec.Code, uc.enabled)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/schedules/s1/disable", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || uc.disabled != "s1" {
		t.Fatalf("disable failed: code=%d disabled=%q", rec.Code, uc.disabled)
	}
}

func TestRunScheduleNowAcceptsAndDispatches(t *testing.T) {
	uc := &fakeScheduleUC{ranNow: make(chan string, 1)}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	req := httptest.NewRequest(http.MethodPost, "/api/schedules/s1/run", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d body=%s", rec.Code, rec.Body.String())
	}
	select {
	case id := <-uc.ranNow:
		if id != "s1" {
			t.Fatalf("ran the wrong job: %q", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the job was never dispatched")
	}
}

func TestRunScheduleNowUnknownJobIs404(t *testing.T) {
	uc := &fakeScheduleUC{getErr: repository.ErrNotFound, ranNow: make(chan string, 1)}
	r := newScheduleRouter(t, uc, &fakeJobRunReader{})

	req := httptest.NewRequest(http.MethodPost, "/api/schedules/nope/run", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	select {
	case id := <-uc.ranNow:
		t.Fatalf("expected no dispatch, ran %q", id)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestListScheduleRuns(t *testing.T) {
	jr := &fakeJobRunReader{runs: []domain.JobRun{{ID: "jr1", JobID: "s1", Status: domain.JobRunStatusCompleted}}}
	r := newScheduleRouter(t, &fakeScheduleUC{}, jr)

	req := httptest.NewRequest(http.MethodGet, "/api/schedules/s1/runs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var runs []domain.JobRun
	json.Unmarshal(rec.Body.Bytes(), &runs)
	if len(runs) != 1 || runs[0].ID != "jr1" {
		t.Fatalf("unexpected runs: %+v", runs)
	}
}

// RunNow answers 202 and finishes the work on a detached goroutine. On
// context.Background() that goroutine is in none of the shutdown wait sets, so
// a manual 运行一次 in flight during a deploy writes into a closing database —
// leaving a job_run at 'running' forever. It must run on a context shutdown can
// cancel.
func TestRunNowUsesACancellableBackgroundContext(t *testing.T) {
	ran := make(chan context.Context, 1)
	uc := &fakeScheduleUC{onRunNow: func(ctx context.Context) { ran <- ctx }}
	shutdown, cancel := context.WithCancel(context.Background())
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		ScheduleHandler:  NewScheduleHandler(uc, &fakeJobRunReader{}).WithBackground(shutdown),
		AllowedOrigins:   []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/schedules/s1/run", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	select {
	case ctx := <-ran:
		cancel()
		select {
		case <-ctx.Done():
			// Shutdown reaches the detached work.
		case <-time.After(time.Second):
			t.Fatal("the detached run does not observe shutdown")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RunNow was never called")
	}
}
