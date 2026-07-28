package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeNotifUC struct {
	items       []domain.Notification
	unread      int
	markReadID  string
	allRead     bool
	deletedID   string
	deletedRead bool
	err         error
}

func (f *fakeNotifUC) DeleteRead(_ context.Context, _ string) (int64, error) {
	f.deletedRead = true
	return 4, f.err
}

func (f *fakeNotifUC) List(_ context.Context, _ string, _ bool, _ int) ([]domain.Notification, error) {
	return f.items, f.err
}
func (f *fakeNotifUC) UnreadCount(_ context.Context, _ string) (int, error) { return f.unread, f.err }
func (f *fakeNotifUC) MarkRead(_ context.Context, _ string, id string) error {
	f.markReadID = id
	return f.err
}
func (f *fakeNotifUC) MarkAllRead(_ context.Context, _ string) error {
	f.allRead = true
	return f.err
}
func (f *fakeNotifUC) Delete(_ context.Context, _ string, id string) error {
	f.deletedID = id
	return f.err
}

func newNotificationRouter(t *testing.T, nuc *fakeNotifUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		AlertHandler:        NewAlertHandler(&fakeAlertUC{}),
		NotificationHandler: NewNotificationHandler(nuc),
		AllowedOrigins:      []string{"*"},
	})
}

func doNotificationRequest(t *testing.T, nuc *fakeNotifUC, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	r := newNotificationRouter(t, nuc)
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestListNotifications(t *testing.T) {
	nuc := &fakeNotifUC{items: []domain.Notification{{ID: "n1", Title: "警告"}}}
	rec := doNotificationRequest(t, nuc, http.MethodGet, "/api/notifications")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "警告") {
		t.Fatalf("expected notification title in body, got %s", rec.Body.String())
	}
}

func TestUnreadCount(t *testing.T) {
	rec := doNotificationRequest(t, &fakeNotifUC{unread: 7}, http.MethodGet, "/api/notifications/unread-count")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "7") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMarkNotificationRead(t *testing.T) {
	nuc := &fakeNotifUC{}
	rec := doNotificationRequest(t, nuc, http.MethodPost, "/api/notifications/n9/read")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if nuc.markReadID != "n9" {
		t.Fatalf("expected id forwarded, got %q", nuc.markReadID)
	}
}

func TestMarkNotificationReadNotFound(t *testing.T) {
	nuc := &fakeNotifUC{err: repository.ErrNotFound}
	rec := doNotificationRequest(t, nuc, http.MethodPost, "/api/notifications/nope/read")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMarkAllNotificationsRead(t *testing.T) {
	nuc := &fakeNotifUC{}
	rec := doNotificationRequest(t, nuc, http.MethodPost, "/api/notifications/mark-all-read")
	if rec.Code != http.StatusOK || !nuc.allRead {
		t.Fatalf("status=%d allRead=%v", rec.Code, nuc.allRead)
	}
}

func TestDeleteNotification(t *testing.T) {
	nuc := &fakeNotifUC{}
	rec := doNotificationRequest(t, nuc, http.MethodDelete, "/api/notifications/n3")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d body=%s", rec.Code, rec.Body.String())
	}
	if nuc.deletedID != "n3" {
		t.Fatalf("expected id forwarded, got %q", nuc.deletedID)
	}
}

func TestDeleteNotificationNotFound(t *testing.T) {
	nuc := &fakeNotifUC{err: repository.ErrNotFound}
	rec := doNotificationRequest(t, nuc, http.MethodDelete, "/api/notifications/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteReadNotificationsClearsOnlyTheReadOnes(t *testing.T) {
	uc := &fakeNotifUC{}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		NotificationHandler: NewNotificationHandler(uc),
		AllowedOrigins:      []string{"*"},
	})

	req := httptest.NewRequest(http.MethodDelete, "/api/notifications/read", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !uc.deletedRead {
		t.Fatal("the handler should ask the use case to clear read notifications")
	}
	if !strings.Contains(rec.Body.String(), `"deleted"`) {
		t.Fatalf("the response should report how many went: %s", rec.Body.String())
	}
}
