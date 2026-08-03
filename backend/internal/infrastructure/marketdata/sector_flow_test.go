package marketdata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func stubSectorFlow(t *testing.T, h http.HandlerFunc) SectorFlowProvider {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := NewSectorFlowProvider(SectorFlowArgs{})
	p.baseURL = srv.URL
	p.now = func() time.Time { return time.Date(2026, 7, 31, 14, 30, 0, 0, shanghai()) }
	return p
}

func TestSectorFlowsParsesBothBoards(t *testing.T) {
	var queries []string
	p := stubSectorFlow(t, func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if strings.Contains(r.URL.RawQuery, "po=1") {
			_, _ = w.Write([]byte(`{"rc":0,"data":{"total":496,"diff":[` +
				`{"f3":3.84,"f12":"BK1201","f14":"电子","f62":22205661184.0,"f184":2.82},` +
				`{"f3":5.77,"f12":"BK1207","f14":"计算机","f62":9541697280.0,"f184":5.11}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"rc":0,"data":{"total":496,"diff":[` +
			`{"f3":-1.2,"f12":"BK0475","f14":"银行","f62":-3541697280.0,"f184":-4.2}]}}`))
	})

	got, err := p.SectorFlows(context.Background())
	if err != nil {
		t.Fatalf("SectorFlows: %v", err)
	}
	if len(got.TopInflows) != 2 || len(got.TopOutflows) != 1 {
		t.Fatalf("boards = %+v", got)
	}
	// f62 arrives in 元; the AI-facing figure is 亿元, rounded to fen-level noise.
	if got.TopInflows[0].Name != "电子" || got.TopInflows[0].MainInflowYi != 222.06 {
		t.Fatalf("first inflow = %+v", got.TopInflows[0])
	}
	if got.TopOutflows[0].Name != "银行" || got.TopOutflows[0].MainInflowYi != -35.42 {
		t.Fatalf("first outflow = %+v", got.TopOutflows[0])
	}
	if got.AsOf != "2026-07-31 14:30" {
		t.Fatalf("as_of = %q", got.AsOf)
	}
	if len(queries) != 2 {
		t.Fatalf("expected 2 upstream calls, got %d", len(queries))
	}
	for _, want := range []string{"fid=f62", "fs=m:90+t:2", "pz=10"} {
		if !contains(queries[0], want) {
			t.Fatalf("query %q missing %q", queries[0], want)
		}
	}
}

func TestSectorFlowsToleratesDashValues(t *testing.T) {
	p := stubSectorFlow(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":0,"data":{"diff":[{"f3":"-","f12":"BK1201","f14":"电子","f62":100000000.0,"f184":"-"}]}}`))
	})
	got, err := p.SectorFlows(context.Background())
	if err != nil {
		t.Fatalf("SectorFlows: %v", err)
	}
	if got.TopInflows[0].ChangePct != 0 || got.TopInflows[0].MainInflowYi != 1 {
		t.Fatalf("dash values should read as 0: %+v", got.TopInflows[0])
	}
}

func TestSectorFlowsEmptyDataIsAnError(t *testing.T) {
	p := stubSectorFlow(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":0,"data":null}`))
	})
	if _, err := p.SectorFlows(context.Background()); err == nil {
		t.Fatal("expected error on empty data")
	}
}

type fakeSectorFlowSource struct {
	calls int
	fail  bool
}

func (f *fakeSectorFlowSource) SectorFlows(_ context.Context) (domain.MarketContext, error) {
	f.calls++
	if f.fail {
		return domain.MarketContext{}, errors.New("upstream down")
	}
	return domain.MarketContext{
		AsOf:       "2026-07-31 14:30",
		TopInflows: []domain.SectorFlow{{Name: "电子", MainInflowYi: 222.06}},
	}, nil
}

func TestCachingSectorFlowServesWithinTTL(t *testing.T) {
	src := &fakeSectorFlowSource{}
	cache := NewCachingSectorFlow(src, 15*time.Minute)
	at := time.Date(2026, 7, 31, 14, 0, 0, 0, time.UTC)
	cache.now = func() time.Time { return at }

	first, err := cache.SectorFlows(context.Background())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	// A caller mutating its copy must not poison the cache.
	first.TopInflows[0].Name = "mutated"

	at = at.Add(10 * time.Minute)
	second, err := cache.SectorFlows(context.Background())
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("expected 1 upstream call, got %d", src.calls)
	}
	if second.TopInflows[0].Name != "电子" {
		t.Fatalf("cache was mutated through a caller's copy: %+v", second.TopInflows[0])
	}

	at = at.Add(10 * time.Minute)
	if _, err := cache.SectorFlows(context.Background()); err != nil {
		t.Fatalf("third: %v", err)
	}
	if src.calls != 2 {
		t.Fatalf("expected refetch after TTL, got %d calls", src.calls)
	}
}

func TestCachingSectorFlowDoesNotCacheFailures(t *testing.T) {
	src := &fakeSectorFlowSource{fail: true}
	cache := NewCachingSectorFlow(src, 15*time.Minute)
	if _, err := cache.SectorFlows(context.Background()); err == nil {
		t.Fatal("expected error")
	}
	src.fail = false
	got, err := cache.SectorFlows(context.Background())
	if err != nil {
		t.Fatalf("recovery fetch: %v", err)
	}
	if len(got.TopInflows) != 1 || src.calls != 2 {
		t.Fatalf("expected a live retry after a failure, calls=%d", src.calls)
	}
}
