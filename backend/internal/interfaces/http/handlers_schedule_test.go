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

type fakeScheduleUC struct {
	created   application.CreateScheduleCommand
	createErr error
	getResult domain.ScheduledJob
	getErr    error
	enabled   string
	disabled  string
	deleted   string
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
func (f *fakeScheduleUC) Update(_ context.Context, _, _ string, _ application.UpdateScheduleCommand) error {
	return nil
}
func (f *fakeScheduleUC) Enable(_ context.Context, _, id string) error  { f.enabled = id; return nil }
func (f *fakeScheduleUC) Disable(_ context.Context, _, id string) error { f.disabled = id; return nil }
func (f *fakeScheduleUC) Delete(_ context.Context, _, id string) error  { f.deleted = id; return nil }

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
