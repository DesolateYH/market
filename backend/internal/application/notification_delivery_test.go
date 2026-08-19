package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// deliveryStore records what Dispatch wrote and what it later noted.
type deliveryStore struct {
	NotificationStore
	created   domain.Notification
	noted     string
	notedID   string
	notedUser string
	noteErr   error
	createErr error
}

func (s *deliveryStore) Create(_ context.Context, _ string, n domain.Notification) (string, error) {
	s.created = n
	if s.createErr != nil {
		return "", s.createErr
	}
	return "n1", nil
}

func (s *deliveryStore) NoteDeliveryError(_ context.Context, userID, id, message string) error {
	s.notedUser, s.notedID, s.noted = userID, id, message
	return s.noteErr
}

type failingChannel struct {
	name  string
	err   error
	calls int
}

func (c *failingChannel) Name() string { return c.name }

func (c *failingChannel) Send(context.Context, domain.Notification) error {
	c.calls++
	return c.err
}

func deliveryService(store *deliveryStore, channels ...NotificationChannel) *NotificationService {
	return NewNotificationService(store, channels...)
}

// The defect: an outbound channel that failed was discarded with `_ = ch.Send(...)`.
// Someone who set up SMTP so a stop-loss would reach them by email could go a month
// without learning nothing had been delivered — the in-app copy always succeeds and
// looks identical either way.
func TestDispatchRecordsAChannelThatFailed(t *testing.T) {
	store := &deliveryStore{}
	channel := &failingChannel{name: "smtp", err: errors.New("dial tcp: connection refused")}

	id, err := deliveryService(store, channel).
		Dispatch(context.Background(), "u1", domain.Notification{Title: "告警"}, []string{"inapp", "smtp"})
	if err != nil {
		t.Fatalf("a failed channel must not fail the dispatch: %v", err)
	}
	if id != "n1" {
		t.Fatalf("id = %q; the in-app copy is the record that always exists", id)
	}
	if store.notedID != "n1" || store.notedUser != "u1" {
		t.Fatalf("nothing was noted against the notification (user=%q id=%q)", store.notedUser, store.notedID)
	}
	// The channel and the upstream's own words: "邮件没发出去" without a reason is
	// not something anyone can act on.
	if !strings.Contains(store.noted, "smtp") || !strings.Contains(store.noted, "connection refused") {
		t.Fatalf("note = %q, want the channel and the reason", store.noted)
	}
}

// A dispatch where everything went out leaves no note, so a note on a row means
// something went wrong rather than meaning a row was dispatched.
func TestDispatchNotesNothingWhenEveryChannelAccepts(t *testing.T) {
	store := &deliveryStore{}
	channel := &failingChannel{name: "smtp"}

	if _, err := deliveryService(store, channel).
		Dispatch(context.Background(), "u1", domain.Notification{Title: "告警"}, []string{"smtp"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if store.noted != "" {
		t.Fatalf("note = %q for a clean dispatch", store.noted)
	}
}

// A channel the user asked for that this deployment does not have is a different
// failure from one that tried and could not: asking for email on a build with no
// mailer configured has to say so, not silently succeed.
func TestDispatchReportsAChannelThatDoesNotExist(t *testing.T) {
	store := &deliveryStore{}

	if _, err := deliveryService(store).
		Dispatch(context.Background(), "u1", domain.Notification{Title: "告警"}, []string{"smtp"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if !strings.Contains(store.noted, "smtp") {
		t.Fatalf("note = %q, want the unconfigured channel named", store.noted)
	}
}

// inapp is the archive itself, so it is never a delivery that could fail.
func TestDispatchNeverNotesTheInAppChannel(t *testing.T) {
	store := &deliveryStore{}

	if _, err := deliveryService(store).
		Dispatch(context.Background(), "u1", domain.Notification{Title: "告警"}, []string{"inapp"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if store.noted != "" {
		t.Fatalf("note = %q; the in-app copy is the row itself", store.noted)
	}
}

// The note is a courtesy on top of a notification that was already archived. Failing
// to write it must not turn a delivered alert into an error the caller reports.
func TestDispatchSurvivesAFailureToRecordTheFailure(t *testing.T) {
	store := &deliveryStore{noteErr: errors.New("db busy")}
	channel := &failingChannel{name: "smtp", err: errors.New("smtp down")}

	id, err := deliveryService(store, channel).
		Dispatch(context.Background(), "u1", domain.Notification{Title: "告警"}, []string{"smtp"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if id != "n1" {
		t.Fatalf("id = %q", id)
	}
}

// Several channels failing produce one note naming both, not two notes overwriting
// each other.
func TestDispatchNotesEveryChannelThatFailed(t *testing.T) {
	store := &deliveryStore{}
	if _, err := deliveryService(store,
		&failingChannel{name: "smtp", err: errors.New("smtp down")},
		&failingChannel{name: "webhook", err: errors.New("404")}).
		Dispatch(context.Background(), "u1", domain.Notification{Title: "告警"}, []string{"smtp", "webhook"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if !strings.Contains(store.noted, "smtp") || !strings.Contains(store.noted, "webhook") {
		t.Fatalf("note = %q, want both channels", store.noted)
	}
}
