package application

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidTicket covers every way a ticket fails to authorize: malformed, forged,
// or expired. Deliberately one error — telling a caller which of the three it was
// helps an attacker and helps nobody else.
var ErrInvalidTicket = errors.New("下载凭据无效或已过期")

// StreamTicketTTL is how long a ticket is good for.
//
// Long enough to click a link and let a browser start the transfer, short enough that
// a copy recovered from a log is worthless. The session token this replaces in URLs
// is valid for thirty days.
const StreamTicketTTL = 2 * time.Minute

// StreamTickets issues and verifies short-lived, URL-safe credentials for requests
// that cannot carry an Authorization header.
//
// Two kinds of request need that: a browser download started from an <a href>, and an
// EventSource stream. Both were passing the session token as a query parameter, which
// nginx writes into its access log in full — so every export left a live thirty-day
// credential in a plaintext file on a box that also serves over unencrypted HTTP.
//
// Tickets are signed rather than stored: the payload carries the account and an
// expiry, and the signature is over both. That keeps the whole thing stateless (no
// table, no sweep, no lock) and means a ticket cannot be extended by replaying it.
// The key is generated at startup, so a restart invalidates outstanding tickets —
// which costs a user one retried download and is the right trade for holding no
// long-lived secret.
type StreamTickets struct {
	key []byte
	now func() time.Time
}

// NewStreamTickets generates a fresh signing key.
func NewStreamTickets() (*StreamTickets, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("stream tickets: generate key: %w", err)
	}
	return &StreamTickets{key: key, now: time.Now}, nil
}

// WithClock replaces the clock, for tests.
func (s *StreamTickets) WithClock(now func() time.Time) *StreamTickets {
	if now != nil {
		s.now = now
	}
	return s
}

// Issue returns a ticket for the account and when it stops working.
func (s *StreamTickets) Issue(userID string) (string, time.Time) {
	expires := s.now().Add(StreamTicketTTL)
	// The separator is not a valid character in either half, so the payload cannot be
	// split into a different (account, expiry) pair than the one signed.
	payload := base64.RawURLEncoding.EncodeToString([]byte(userID)) + "." +
		strconv.FormatInt(expires.Unix(), 10)
	return payload + "." + s.sign(payload), expires
}

// Verify returns the account a ticket belongs to.
func (s *StreamTickets) Verify(ticket string) (string, error) {
	parts := strings.Split(ticket, ".")
	if len(parts) != 3 {
		return "", ErrInvalidTicket
	}
	payload := parts[0] + "." + parts[1]
	// Signature first: an expiry check on an unverified payload is a check on
	// attacker-supplied data.
	if !hmac.Equal([]byte(s.sign(payload)), []byte(parts[2])) {
		return "", ErrInvalidTicket
	}
	expires, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", ErrInvalidTicket
	}
	if s.now().After(time.Unix(expires, 0)) {
		return "", ErrInvalidTicket
	}
	userID, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || len(userID) == 0 {
		return "", ErrInvalidTicket
	}
	return string(userID), nil
}

func (s *StreamTickets) sign(payload string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
