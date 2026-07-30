package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func stubIndexHistory(t *testing.T, h http.HandlerFunc) IndexHistoryProvider {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := NewIndexHistoryProvider(IndexHistoryArgs{})
	p.baseURL = srv.URL
	return p
}

func TestIndexHistoryParsesDailyCloses(t *testing.T) {
	var gotQuery string
	p := stubIndexHistory(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`[{"day":"2026-06-17","open":"4859.701","high":"4933.929","low":"4859.701","close":"4931.386","volume":"27605395000"},` +
			`{"day":"2026-06-18","open":"4916.044","high":"4976.891","low":"4916.044","close":"4941.599","volume":"33445990200"}]`))
	})

	closes, err := p.DailyCloses(context.Background(), "sh000300", 30)
	if err != nil {
		t.Fatalf("DailyCloses: %v", err)
	}
	if len(closes) != 2 {
		t.Fatalf("expected 2 closes, got %d", len(closes))
	}
	if closes[0].Close != 4931.386 || closes[1].Close != 4941.599 {
		t.Fatalf("closes = %+v", closes)
	}
	// Dates are Shanghai calendar days: a bar labelled 2026-06-17 must not land on
	// the 16th for a caller comparing against a Shanghai-afternoon timestamp.
	y, m, d := closes[0].Date.In(shanghai()).Date()
	if y != 2026 || m != time.June || d != 17 {
		t.Fatalf("first date = %s", closes[0].Date)
	}
	for _, want := range []string{"symbol=sh000300", "datalen=30", "scale=240"} {
		if !contains(gotQuery, want) {
			t.Fatalf("query %q missing %q", gotQuery, want)
		}
	}
}

func TestIndexHistorySortsOldestFirst(t *testing.T) {
	p := stubIndexHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"day":"2026-06-18","close":"200"},{"day":"2026-06-17","close":"100"}]`))
	})
	closes, err := p.DailyCloses(context.Background(), "sh000300", 30)
	if err != nil {
		t.Fatalf("DailyCloses: %v", err)
	}
	if closes[0].Close != 100 || closes[1].Close != 200 {
		t.Fatalf("expected oldest first, got %+v", closes)
	}
}

func TestIndexHistorySkipsUnusableBars(t *testing.T) {
	p := stubIndexHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"day":"2026-06-17","close":"100"},{"day":"","close":"110"},{"day":"2026-06-18","close":"0"},` +
			`{"day":"2026-06-19","close":"abc"},{"day":"2026-06-20","close":"120"}]`))
	})
	closes, err := p.DailyCloses(context.Background(), "sh000300", 30)
	if err != nil {
		t.Fatalf("DailyCloses: %v", err)
	}
	if len(closes) != 2 || closes[0].Close != 100 || closes[1].Close != 120 {
		t.Fatalf("expected only the two usable bars, got %+v", closes)
	}
}

func TestIndexHistoryRejectsUpstreamFailure(t *testing.T) {
	p := stubIndexHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	if _, err := p.DailyCloses(context.Background(), "sh000300", 30); err == nil {
		t.Fatal("expected an error on a 502")
	}
}

func TestIndexHistoryRejectsEmptyHistory(t *testing.T) {
	p := stubIndexHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	})
	if _, err := p.DailyCloses(context.Background(), "sh000300", 30); err == nil {
		t.Fatal("expected an error when the index has no bars")
	}
}

func TestIndexHistoryClampsBars(t *testing.T) {
	var gotQuery string
	p := stubIndexHistory(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`[{"day":"2026-06-17","close":"100"}]`))
	})
	if _, err := p.DailyCloses(context.Background(), "sh000300", 0); err != nil {
		t.Fatalf("DailyCloses: %v", err)
	}
	if contains(gotQuery, "datalen=0") {
		t.Fatalf("a zero bar count reached upstream: %q", gotQuery)
	}
	if _, err := p.DailyCloses(context.Background(), "sh000300", 99999); err != nil {
		t.Fatalf("DailyCloses: %v", err)
	}
	if contains(gotQuery, "datalen=99999") {
		t.Fatalf("an unbounded bar count reached upstream: %q", gotQuery)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
