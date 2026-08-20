package application

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func testTickets(t *testing.T, now time.Time) *StreamTickets {
	t.Helper()
	tickets, err := NewStreamTickets()
	if err != nil {
		t.Fatalf("NewStreamTickets: %v", err)
	}
	return tickets.WithClock(func() time.Time { return now })
}

func TestTicketRoundTrip(t *testing.T) {
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	tickets := testTickets(t, now)

	ticket, expires := tickets.Issue("user-1")
	if !expires.After(now) {
		t.Fatalf("expiry %v is not in the future", expires)
	}
	got, err := tickets.Verify(ticket)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got != "user-1" {
		t.Fatalf("account = %q", got)
	}
}

// The whole point of the short life: a copy recovered from an access log has to be
// worthless. The session token it replaces in URLs is good for thirty days.
func TestTicketExpires(t *testing.T) {
	issued := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	tickets := testTickets(t, issued)
	ticket, _ := tickets.Issue("user-1")

	tickets.WithClock(func() time.Time { return issued.Add(StreamTicketTTL + time.Second) })
	if _, err := tickets.Verify(ticket); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("an expired ticket verified: %v", err)
	}
	if StreamTicketTTL > 5*time.Minute {
		t.Fatalf("TTL %v is long enough to be worth stealing from a log", StreamTicketTTL)
	}
}

// A ticket carries its own expiry, so it must not be possible to push that expiry out
// by editing the payload.
func TestTicketExpiryCannotBeExtended(t *testing.T) {
	issued := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	tickets := testTickets(t, issued)
	ticket, _ := tickets.Issue("user-1")

	parts := strings.Split(ticket, ".")
	forged := parts[0] + "." + "99999999999" + "." + parts[2]
	if _, err := tickets.Verify(forged); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("a rewritten expiry verified: %v", err)
	}
}

// Nor by editing the account, which would turn a ticket for one user into a ticket for
// another.
func TestTicketAccountCannotBeSwapped(t *testing.T) {
	tickets := testTickets(t, time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC))
	mine, _ := tickets.Issue("user-1")
	theirs, _ := tickets.Issue("user-2")

	minePart := strings.Split(mine, ".")
	theirsPart := strings.Split(theirs, ".")
	// Their account with my signature.
	if _, err := tickets.Verify(theirsPart[0] + "." + minePart[1] + "." + minePart[2]); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("a swapped account verified: %v", err)
	}
}

// A ticket signed by a different server (or by nothing at all) must not work.
func TestTicketFromAnotherKeyIsRejected(t *testing.T) {
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	mine := testTickets(t, now)
	other := testTickets(t, now)

	ticket, _ := other.Issue("user-1")
	if _, err := mine.Verify(ticket); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("a foreign ticket verified: %v", err)
	}
}

// Two servers must not accidentally share a key, or one deployment's tickets would
// open another's.
func TestEachServerGetsItsOwnKey(t *testing.T) {
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	a, b := testTickets(t, now), testTickets(t, now)

	first, _ := a.Issue("user-1")
	second, _ := b.Issue("user-1")
	if first == second {
		t.Fatal("two independently created services produced identical tickets")
	}
}

func TestMalformedTicketsAreRejected(t *testing.T) {
	tickets := testTickets(t, time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC))
	for _, bad := range []string{
		"", ".", "a.b", "a.b.c.d", "a.b.c",
		"!!!.1800000000.sig",
	} {
		if _, err := tickets.Verify(bad); !errors.Is(err, ErrInvalidTicket) {
			t.Fatalf("%q verified: %v", bad, err)
		}
	}
}

// One error for every failure: telling the caller whether a ticket was forged, stale
// or malformed helps an attacker and nobody else.
func TestTicketFailuresAreIndistinguishable(t *testing.T) {
	issued := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	tickets := testTickets(t, issued)
	ticket, _ := tickets.Issue("user-1")
	expired := tickets.WithClock(func() time.Time { return issued.Add(time.Hour) })

	_, expiredErr := expired.Verify(ticket)
	_, garbageErr := expired.Verify("garbage.1.2")
	if expiredErr.Error() != garbageErr.Error() {
		t.Fatalf("distinguishable failures: %q vs %q", expiredErr, garbageErr)
	}
}

// The ticket goes in a URL, so it has to survive one without escaping.
func TestTicketIsURLSafe(t *testing.T) {
	tickets := testTickets(t, time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC))
	ticket, _ := tickets.Issue("user/with+odd=chars")

	if strings.ContainsAny(ticket, "/+= &?#") {
		t.Fatalf("ticket needs escaping in a URL: %q", ticket)
	}
	got, err := tickets.Verify(ticket)
	if err != nil || got != "user/with+odd=chars" {
		t.Fatalf("round trip lost the account: %q %v", got, err)
	}
}
