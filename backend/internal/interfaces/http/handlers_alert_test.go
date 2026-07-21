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

type fakeAlertUC struct {
	created        domain.AlertRule
	createErr      error
	testRes        application.TestResult
	eventsSeverity string
}

func (f *fakeAlertUC) CreateRule(_ context.Context, _ string, rule domain.AlertRule) (string, error) {
	f.created = rule
	if f.createErr != nil {
		return "", f.createErr
	}
	return "alert-1", nil
}
func (f *fakeAlertUC) GetRule(_ context.Context, _, _ string) (domain.AlertRule, error) {
	return domain.AlertRule{ID: "a1", Name: "r"}, nil
}
func (f *fakeAlertUC) ListRules(_ context.Context, _, _ string) ([]domain.AlertRule, error) {
	return []domain.AlertRule{{ID: "a1", Name: "r"}}, nil
}
func (f *fakeAlertUC) UpdateRule(_ context.Context, _, _ string, _ domain.AlertRule) error {
	return nil
}
func (f *fakeAlertUC) DeleteRule(_ context.Context, _, _ string) error { return nil }
func (f *fakeAlertUC) TestRule(_ context.Context, _, _ string) (application.TestResult, error) {
	return f.testRes, nil
}
func (f *fakeAlertUC) ListEvents(_ context.Context, _, _, severity string, _ int) ([]domain.AlertEvent, error) {
	f.eventsSeverity = severity
	return []domain.AlertEvent{{ID: "e1", Message: "fired"}}, nil
}

type fakeNotificationUC struct{}

func (fakeNotificationUC) List(_ context.Context, _ string, _ bool, _ int) ([]domain.Notification, error) {
	return []domain.Notification{{ID: "n1", Title: "t"}}, nil
}
func (fakeNotificationUC) UnreadCount(_ context.Context, _ string) (int, error) { return 3, nil }
func (fakeNotificationUC) MarkRead(_ context.Context, _, _ string) error        { return nil }
func (fakeNotificationUC) MarkAllRead(_ context.Context, _ string) error        { return nil }
func (fakeNotificationUC) Delete(_ context.Context, _, _ string) error          { return nil }

func newAlertRouter(t *testing.T, auc *fakeAlertUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		AlertHandler:        NewAlertHandler(auc),
		NotificationHandler: NewNotificationHandler(fakeNotificationUC{}),
		AllowedOrigins:      []string{"*"},
	})
}

func TestCreateAlert(t *testing.T) {
	auc := &fakeAlertUC{}
	r := newAlertRouter(t, auc)
	body, _ := json.Marshal(map[string]any{
		"portfolio_id": "p1", "name": "drop", "metric": "holding_price_abs",
		"comparator": "lt", "threshold": 150, "code": "AAPL", "channels": []string{"inapp"}, "enabled": true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/alerts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auc.created.Name != "drop" || auc.created.Metric != domain.MetricHoldingPriceAbs || auc.created.Code != "AAPL" {
		t.Fatalf("create not forwarded: %+v", auc.created)
	}
}

func TestCreateAlertInvalid(t *testing.T) {
	auc := &fakeAlertUC{createErr: domain.ErrInvalidAlert}
	r := newAlertRouter(t, auc)
	body, _ := json.Marshal(map[string]any{"portfolio_id": "p1", "name": "", "metric": "holding_price_abs", "comparator": "lt"})
	req := httptest.NewRequest(http.MethodPost, "/api/alerts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestAlertTest(t *testing.T) {
	auc := &fakeAlertUC{testRes: application.TestResult{WouldTrigger: true, ObservedValue: 148, Message: "x"}}
	r := newAlertRouter(t, auc)
	req := httptest.NewRequest(http.MethodPost, "/api/alerts/a1/test", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var res application.TestResult
	json.Unmarshal(rec.Body.Bytes(), &res)
	if !res.WouldTrigger || res.ObservedValue != 148 {
		t.Fatalf("unexpected test result: %+v", res)
	}
}

func TestNotificationsUnreadCount(t *testing.T) {
	r := newAlertRouter(t, &fakeAlertUC{})
	req := httptest.NewRequest(http.MethodGet, "/api/notifications/unread-count", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var resp map[string]int
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["count"] != 3 {
		t.Fatalf("expected count 3, got %v", resp)
	}
}

func TestNotificationsMarkAllRead(t *testing.T) {
	r := newAlertRouter(t, &fakeAlertUC{})
	req := httptest.NewRequest(http.MethodPost, "/api/notifications/mark-all-read", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestListAlertEventsSeverityFilter(t *testing.T) {
	auc := &fakeAlertUC{}
	r := newAlertRouter(t, auc)
	req := httptest.NewRequest(http.MethodGet, "/api/alert-events?severity=warning", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auc.eventsSeverity != "warning" {
		t.Fatalf("expected severity forwarded, got %q", auc.eventsSeverity)
	}
}

func TestListAlertEventsRejectsInvalidSeverity(t *testing.T) {
	auc := &fakeAlertUC{}
	r := newAlertRouter(t, auc)
	req := httptest.NewRequest(http.MethodGet, "/api/alert-events?severity=bogus", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid severity, got %d body=%s", rec.Code, rec.Body.String())
	}
}
