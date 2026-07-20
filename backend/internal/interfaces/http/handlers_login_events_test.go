package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeLoginEventReader struct {
	rows       []repository.LoginEventRow
	total      int
	lastFilter repository.LoginEventFilter
}

func (f *fakeLoginEventReader) List(_ context.Context, flt repository.LoginEventFilter) ([]repository.LoginEventRow, int, error) {
	f.lastFilter = flt
	return f.rows, f.total, nil
}

func TestLoginEventsHandler_ListAdminOnly(t *testing.T) {
	name := "alice"
	reader := &fakeLoginEventReader{
		total: 1,
		rows: []repository.LoginEventRow{{
			Event: domain.LoginEvent{
				ID: "e1", UserID: "u-1", EventType: domain.LoginSuccess,
				IP: "1.1.1.1", UserAgent: "ua", CreatedAt: time.Unix(1000, 0).UTC(),
			},
			UserName: &name,
		}},
	}

	// 管理员可访问
	adminAuth := newTestAuth("admin-1", "admin")
	r := newTestRouter(RouterArgs{
		Auth: adminAuth, AuthHandler: NewAuthHandler(adminAuth),
		LoginEventHandler: NewLoginEventHandler(reader),
		AllowedOrigins:    []string{"*"},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/login-events?only_failures=true&limit=10", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("admin status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Items []struct {
			ID        string  `json:"id"`
			UserID    *string `json:"userId"`
			UserName  *string `json:"userName"`
			EventType string  `json:"eventType"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Total != 1 || len(resp.Items) != 1 || resp.Items[0].EventType != "login_success" {
		t.Fatalf("unexpected resp: %+v", resp)
	}
	if !reader.lastFilter.OnlyFailures {
		t.Fatalf("only_failures not parsed into filter")
	}

	// 普通用户被拒
	userAuth := newTestAuth("u-2", "user")
	r2 := newTestRouter(RouterArgs{
		Auth: userAuth, AuthHandler: NewAuthHandler(userAuth),
		LoginEventHandler: NewLoginEventHandler(reader),
		AllowedOrigins:    []string{"*"},
	})
	req2 := httptest.NewRequest(http.MethodGet, "/api/login-events", nil)
	w2 := httptest.NewRecorder()
	r2.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("non-admin status = %d, want 403", w2.Code)
	}
}

func TestLoginEventsHandler_ClampsLimit(t *testing.T) {
	reader := &fakeLoginEventReader{}
	adminAuth := newTestAuth("admin-1", "admin")
	r := newTestRouter(RouterArgs{
		Auth: adminAuth, AuthHandler: NewAuthHandler(adminAuth),
		LoginEventHandler: NewLoginEventHandler(reader),
		AllowedOrigins:    []string{"*"},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/login-events?limit=99999999", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if reader.lastFilter.Limit != 1000 {
		t.Fatalf("limit = %d, want clamped to 1000", reader.lastFilter.Limit)
	}
}
