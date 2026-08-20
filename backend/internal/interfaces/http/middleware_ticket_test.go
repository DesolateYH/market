package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
)

func newTickets(t *testing.T) *application.StreamTickets {
	t.Helper()
	tickets, err := application.NewStreamTickets()
	if err != nil {
		t.Fatalf("NewStreamTickets: %v", err)
	}
	return tickets
}

// A browser download started from an <a href> and an EventSource cannot set a header,
// so they carry a ticket instead of the session token — which nginx would write into
// its access log in full.
func TestATicketAuthorizesADownload(t *testing.T) {
	tickets := newTickets(t)
	ticket, _ := tickets.Issue("u1")
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "user"),
		Tickets:        tickets,
		BackupHandler:  NewBackupHandler(oneBook(), wlReader{oneBook()}, oneBook(), oneBook()),
		AllowedOrigins: []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/backup?ticket="+ticket, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// The parameter this replaces has to stop working, or the credential keeps landing in
// the log via any client that still sends it.
func TestTheSessionTokenNoLongerWorksInTheQueryString(t *testing.T) {
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "user"),
		Tickets:        newTickets(t),
		BackupHandler:  NewBackupHandler(oneBook(), wlReader{oneBook()}, oneBook(), oneBook()),
		AllowedOrigins: []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/backup?access_token=valid-session", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401 — access_token must no longer authorize", rec.Code)
	}
}

func TestAForgedTicketIsRejected(t *testing.T) {
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "user"),
		Tickets:        newTickets(t),
		BackupHandler:  NewBackupHandler(oneBook(), wlReader{oneBook()}, oneBook(), oneBook()),
		AllowedOrigins: []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/backup?ticket=a.1800000000.forged", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

// A ticket travels in URLs and therefore in logs, so it must not be able to administer
// anything however long it is valid for.
func TestATicketCannotReachAnAdminRoute(t *testing.T) {
	tickets := newTickets(t)
	ticket, _ := tickets.Issue("u1")
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "admin"),
		Tickets:        tickets,
		AllowedOrigins: []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/login-events?ticket="+ticket, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403 — a URL-borne credential must not administer", rec.Code)
	}
}

// A session gets a ticket; a ticket does not get another one, or a copy found in a log
// could renew itself forever and the short life would mean nothing.
func TestATicketCannotMintAnotherTicket(t *testing.T) {
	tickets := newTickets(t)
	ticket, _ := tickets.Issue("u1")
	r := NewRouter(RouterArgs{
		Auth:                newTestAuth("u1", "user"),
		Tickets:             tickets,
		StreamTicketHandler: NewStreamTicketHandler(tickets),
		AllowedOrigins:      []string{"*"},
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/stream-tickets?ticket="+ticket, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403", rec.Code)
	}
}

func TestIssuingATicketFromASession(t *testing.T) {
	tickets := newTickets(t)
	r := NewRouter(RouterArgs{
		Auth:                newTestAuth("u1", "user"),
		Tickets:             tickets,
		StreamTicketHandler: NewStreamTicketHandler(tickets),
		AllowedOrigins:      []string{"*"},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/stream-tickets", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Ticket    string `json:"ticket"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Ticket == "" {
		t.Fatal("no ticket issued")
	}
	// The client needs the expiry to know when to ask again, rather than discovering
	// it from a failed download.
	expires, err := time.Parse(time.RFC3339, out.ExpiresAt)
	if err != nil {
		t.Fatalf("expires_at = %q: %v", out.ExpiresAt, err)
	}
	if !expires.After(time.Now()) {
		t.Fatalf("expiry %v is not in the future", expires)
	}
	// And it must be the session's own account, not something the client asked for.
	if _, err := tickets.Verify(out.Ticket); err != nil {
		t.Fatalf("issued ticket does not verify: %v", err)
	}
	// A ticket in a URL must not need escaping, or every link builder has to remember.
	if strings.ContainsAny(out.Ticket, "/+=&?#") {
		t.Fatalf("ticket needs escaping: %q", out.Ticket)
	}
}
