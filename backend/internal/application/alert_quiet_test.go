package application

import (
	"testing"
	"time"

	"market-backend/internal/domain"
)

func TestOutboundChannelsDuringQuietHours(t *testing.T) {
	night := time.Date(2026, 3, 4, 3, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	day := time.Date(2026, 3, 4, 13, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	rule := domain.AlertRule{Channels: []string{"inapp", "email"}, QuietFrom: "22:00", QuietTo: "08:00"}

	// Inside the window the in-app archive still happens (Dispatch always
	// archives) but nothing goes out.
	if got := outboundChannels(rule, night); len(got) != 0 {
		t.Fatalf("expected no outbound channels at 03:00, got %v", got)
	}
	if got := outboundChannels(rule, day); len(got) != 2 {
		t.Fatalf("expected both channels at 13:00, got %v", got)
	}
}

func TestOutboundChannelsWithoutAQuietWindow(t *testing.T) {
	rule := domain.AlertRule{Channels: []string{"email"}}
	if got := outboundChannels(rule, time.Date(2026, 3, 4, 3, 0, 0, 0, time.UTC)); len(got) != 1 {
		t.Fatalf("a rule with no quiet window must always deliver, got %v", got)
	}
}

func TestOutboundChannelsDefaultsToInApp(t *testing.T) {
	if got := outboundChannels(domain.AlertRule{}, time.Now()); len(got) != 1 || got[0] != "inapp" {
		t.Fatalf("expected the inapp default, got %v", got)
	}
}
