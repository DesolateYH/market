package domain

import (
	"errors"
	"testing"
	"time"
)

func at(hour, minute int) time.Time {
	return time.Date(2026, 3, 4, hour, minute, 0, 0, marketZone())
}

func TestInQuietHoursOvernightWindow(t *testing.T) {
	rule := AlertRule{QuietFrom: "22:00", QuietTo: "08:00"}
	for _, tc := range []struct {
		hour, minute int
		quiet        bool
	}{
		{22, 0, true},   // the boundary is inclusive at the start
		{23, 30, true},  // late night
		{3, 0, true},    // after midnight, still the same window
		{7, 59, true},   // just before it lifts
		{8, 0, false},   // the end boundary is exclusive
		{12, 0, false},  // midday
		{21, 59, false}, // just before it starts
	} {
		if got := rule.InQuietHours(at(tc.hour, tc.minute)); got != tc.quiet {
			t.Errorf("%02d:%02d quiet = %v, want %v", tc.hour, tc.minute, got, tc.quiet)
		}
	}
}

func TestInQuietHoursSameDayWindow(t *testing.T) {
	rule := AlertRule{QuietFrom: "09:30", QuietTo: "15:00"}
	if !rule.InQuietHours(at(11, 0)) {
		t.Error("11:00 should be inside 09:30-15:00")
	}
	if rule.InQuietHours(at(16, 0)) {
		t.Error("16:00 should be outside 09:30-15:00")
	}
	if rule.InQuietHours(at(2, 0)) {
		t.Error("02:00 should be outside 09:30-15:00")
	}
}

func TestInQuietHoursUsesTheMarketZoneNotTheServerZone(t *testing.T) {
	rule := AlertRule{QuietFrom: "22:00", QuietTo: "08:00"}
	// 2026-03-04 15:00 UTC is 23:00 in Shanghai: quiet, even though the server
	// clock says mid-afternoon.
	if !rule.InQuietHours(time.Date(2026, 3, 4, 15, 0, 0, 0, time.UTC)) {
		t.Error("expected the Shanghai hour to decide, not UTC")
	}
}

func TestInQuietHoursOffByDefault(t *testing.T) {
	for name, rule := range map[string]AlertRule{
		"both empty":     {},
		"only from":      {QuietFrom: "22:00"},
		"only to":        {QuietTo: "08:00"},
		"unparseable":    {QuietFrom: "nope", QuietTo: "08:00"},
		"equal endpoint": {QuietFrom: "22:00", QuietTo: "22:00"},
	} {
		t.Run(name, func(t *testing.T) {
			if rule.InQuietHours(at(3, 0)) {
				t.Error("a rule without a usable window must never be quiet")
			}
		})
	}
}

func TestValidateAlertRuleQuietHours(t *testing.T) {
	base := AlertRule{Name: "n", PortfolioID: "p", Metric: MetricPortfolioPricePct, Comparator: ComparatorLT}

	ok := base
	ok.QuietFrom, ok.QuietTo = "22:00", "08:00"
	if err := ValidateAlertRule(ok); err != nil {
		t.Fatalf("a valid window was rejected: %v", err)
	}

	for name, pair := range map[string][2]string{
		"only from":     {"22:00", ""},
		"only to":       {"", "08:00"},
		"bad hour":      {"25:00", "08:00"},
		"bad minute":    {"22:75", "08:00"},
		"not a time":    {"晚上", "08:00"},
		"missing colon": {"2200", "0800"},
		"same endpoint": {"22:00", "22:00"},
	} {
		t.Run(name, func(t *testing.T) {
			r := base
			r.QuietFrom, r.QuietTo = pair[0], pair[1]
			err := ValidateAlertRule(r)
			if err == nil {
				t.Fatalf("expected %v to be rejected", pair)
			}
			if !errors.Is(err, ErrInvalidAlert) {
				t.Fatalf("error should wrap ErrInvalidAlert: %v", err)
			}
		})
	}
}
