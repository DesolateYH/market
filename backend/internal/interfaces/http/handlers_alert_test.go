package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeAlertUC struct {
	created        domain.AlertRule
	createErr      error
	getErr         error
	updated        *domain.AlertRule
	deleted        string
	listPortfolio  string
	testRes        application.TestResult
	eventsSeverity string
	eventsRule     string
	exportRule     string
	exportRows     []application.AlertEventExport
	exportBook     string
	exportSeverity string
}

func (f *fakeAlertUC) CreateRule(_ context.Context, _ string, rule domain.AlertRule) (string, error) {
	f.created = rule
	if f.createErr != nil {
		return "", f.createErr
	}
	return "alert-1", nil
}
func (f *fakeAlertUC) GetRule(_ context.Context, _, _ string) (domain.AlertRule, error) {
	if f.getErr != nil {
		return domain.AlertRule{}, f.getErr
	}
	return domain.AlertRule{ID: "a1", Name: "r"}, nil
}
func (f *fakeAlertUC) ListRules(_ context.Context, _, portfolioID string) ([]domain.AlertRule, error) {
	f.listPortfolio = portfolioID
	return []domain.AlertRule{{ID: "a1", Name: "r"}}, nil
}
func (f *fakeAlertUC) UpdateRule(_ context.Context, _, _ string, rule domain.AlertRule) error {
	f.updated = &rule
	return nil
}
func (f *fakeAlertUC) DeleteRule(_ context.Context, _, id string) error {
	f.deleted = id
	return nil
}
func (f *fakeAlertUC) TestRule(_ context.Context, _, _ string) (application.TestResult, error) {
	return f.testRes, nil
}
func (f *fakeAlertUC) ListEvents(_ context.Context, _ string, filter application.AlertEventFilter, _ int) ([]domain.AlertEvent, error) {
	f.eventsSeverity, f.eventsRule = filter.Severity, filter.RuleID
	return []domain.AlertEvent{{ID: "e1", Message: "fired"}}, nil
}

func (f *fakeAlertUC) ExportEvents(_ context.Context, _ string, filter application.AlertEventFilter) ([]application.AlertEventExport, error) {
	f.exportBook, f.exportSeverity, f.exportRule = filter.PortfolioID, filter.Severity, filter.RuleID
	return f.exportRows, nil
}

type fakeNotificationUC struct{ deleteReadCalled bool }

func (*fakeNotificationUC) List(_ context.Context, _ string, _ bool, _ int) ([]domain.Notification, error) {
	return []domain.Notification{{ID: "n1", Title: "t"}}, nil
}
func (*fakeNotificationUC) UnreadCount(_ context.Context, _ string) (int, error) { return 3, nil }
func (*fakeNotificationUC) MarkRead(_ context.Context, _, _ string) error        { return nil }
func (*fakeNotificationUC) MarkAllRead(_ context.Context, _ string) error        { return nil }
func (*fakeNotificationUC) Delete(_ context.Context, _, _ string) error          { return nil }
func (f *fakeNotificationUC) DeleteRead(_ context.Context, _ string) (int64, error) {
	f.deleteReadCalled = true
	return 4, nil
}

func newAlertRouter(t *testing.T, auc *fakeAlertUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		AlertHandler:        NewAlertHandler(auc),
		NotificationHandler: NewNotificationHandler(&fakeNotificationUC{}),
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

func TestAlertRuleCRUDRoutes(t *testing.T) {
	uc := &fakeAlertUC{}
	r := newAlertRouter(t, uc)

	// list, scoped to a portfolio
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alerts?portfolio_id=p9", nil))
	if rec.Code != http.StatusOK || uc.listPortfolio != "p9" {
		t.Fatalf("list: status=%d portfolio=%q", rec.Code, uc.listPortfolio)
	}

	// get one
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alerts/a1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"a1"`) {
		t.Fatalf("get: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// update
	body, _ := json.Marshal(map[string]any{
		"portfolio_id": "p1", "name": "改名", "metric": "holding_price_abs",
		"comparator": "gt", "threshold": 12.5, "code": "AAPL", "enabled": true,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/alerts/a1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || uc.updated == nil || uc.updated.Name != "改名" || uc.updated.Threshold != 12.5 {
		t.Fatalf("update: status=%d rule=%+v", rec.Code, uc.updated)
	}

	// delete
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/alerts/a1", nil))
	if rec.Code != http.StatusNoContent || uc.deleted != "a1" {
		t.Fatalf("delete: status=%d deleted=%q", rec.Code, uc.deleted)
	}
}

func TestGetAlertRuleNotFoundIs404(t *testing.T) {
	uc := &fakeAlertUC{getErr: repository.ErrNotFound}
	r := newAlertRouter(t, uc)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alerts/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}
