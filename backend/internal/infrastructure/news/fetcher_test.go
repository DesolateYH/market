package news

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// sinaBody renders the minimal shape parseSina understands.
func sinaBody(entries ...[3]string) string {
	rows := make([]string, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, fmt.Sprintf(`{"title":%q,"url":%q,"ctime":%q,"intro":""}`, e[0], e[1], e[2]))
	}
	return `{"result":{"data":[` + strings.Join(rows, ",") + `]}}`
}

func newTestFetcher(t *testing.T, feeds []domain.NewsFeed) *Fetcher {
	t.Helper()
	f := NewFetcher(2 * time.Second)
	f.now = func() time.Time { return time.Unix(9999, 0) }
	f.feeds = func() []domain.NewsFeed { return feeds }
	return f
}

func TestFetchAllMergesDedupesAndSorts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/one":
			// oldest + a story that also appears in the other feed
			fmt.Fprint(w, sinaBody(
				[3]string{"旧闻", "https://x/old", "1000"},
				[3]string{"共同新闻", "https://x/dup", "2000"},
			))
		case "/two":
			fmt.Fprint(w, sinaBody(
				[3]string{"共同新闻（转载）", "https://x/dup", "2000"},
				[3]string{"最新", "https://x/new", "3000"},
			))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	f := newTestFetcher(t, []domain.NewsFeed{
		{SourceKey: "one", SourceLabel: "源一", Category: domain.NewsCategoryMacro, Parser: domain.ParserSina, Endpoint: srv.URL + "/one"},
		{SourceKey: "two", SourceLabel: "源二", Category: domain.NewsCategoryMacro, Parser: domain.ParserSina, Endpoint: srv.URL + "/two"},
	})

	res := f.FetchAll(context.Background())
	if len(res.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", res.Warnings)
	}
	if len(res.Items) != 3 {
		t.Fatalf("expected 3 merged items (one de-duped), got %d: %+v", len(res.Items), res.Items)
	}
	if res.Items[0].URL != "https://x/new" || res.Items[2].URL != "https://x/old" {
		t.Fatalf("items not sorted newest-first: %+v", res.Items)
	}
	// The first feed to yield an ID wins, so the duplicate keeps 源一's labels.
	if res.Items[1].SourceLabel != "源一" {
		t.Fatalf("expected the first-seen copy to win, got %q", res.Items[1].SourceLabel)
	}
	if res.Items[0].FetchedAt != 9999 {
		t.Fatalf("expected the injected fetch time, got %d", res.Items[0].FetchedAt)
	}
}

func TestFetchAllKeepsGoingWhenOneFeedFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			fmt.Fprint(w, sinaBody([3]string{"正常", "https://x/ok", "2000"}))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	f := newTestFetcher(t, []domain.NewsFeed{
		{SourceKey: "bad", SourceLabel: "坏源", Category: domain.NewsCategoryStock, Parser: domain.ParserSina, Endpoint: srv.URL + "/boom"},
		{SourceKey: "ok", SourceLabel: "好源", Category: domain.NewsCategoryMacro, Parser: domain.ParserSina, Endpoint: srv.URL + "/ok"},
	})

	res := f.FetchAll(context.Background())
	if len(res.Items) != 1 || res.Items[0].URL != "https://x/ok" {
		t.Fatalf("expected the healthy feed's item, got %+v", res.Items)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "坏源") || !strings.Contains(res.Warnings[0], "500") {
		t.Fatalf("expected one warning naming the failed feed and status, got %v", res.Warnings)
	}
}

func TestFetchAllReportsUnparsableBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "not json")
	}))
	defer srv.Close()

	f := newTestFetcher(t, []domain.NewsFeed{
		{SourceKey: "weird", SourceLabel: "怪源", Category: domain.NewsCategoryMacro, Parser: domain.ParserSina, Endpoint: srv.URL},
	})

	res := f.FetchAll(context.Background())
	if len(res.Items) != 0 {
		t.Fatalf("expected no items, got %+v", res.Items)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "怪源") {
		t.Fatalf("expected a warning naming the feed, got %v", res.Warnings)
	}
}

func TestFetchAllOnEmptyRegistryIsEmptyNotNil(t *testing.T) {
	res := newTestFetcher(t, nil).FetchAll(context.Background())
	if res.Items == nil || len(res.Items) != 0 || res.Warnings == nil || len(res.Warnings) != 0 {
		t.Fatalf("expected empty (non-nil) slices, got %+v", res)
	}
}
