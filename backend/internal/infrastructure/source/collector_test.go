package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeNewsReader struct {
	items []domain.NewsItem
}

func (f fakeNewsReader) RecentNews(_ context.Context, limit int) ([]domain.NewsItem, error) {
	if limit > 0 && len(f.items) > limit {
		return f.items[:limit], nil
	}
	return f.items, nil
}

func TestCollectMarketNews_PrefersHoldingRelevant(t *testing.T) {
	news := fakeNewsReader{items: []domain.NewsItem{
		{Title: "无关新闻一", Summary: "宏观面消息", SourceLabel: "新浪财经", Category: "宏观", PublishedAt: 100},
		{Title: "贵州茅台发布公告", Summary: "业绩超预期", SourceLabel: "东方财富", Category: "股市", PublishedAt: 90},
		{Title: "无关新闻二", Summary: "其它板块", SourceLabel: "东方财富", Category: "要闻", PublishedAt: 80},
	}}
	c := NewCollector(CollectorArgs{News: news})

	config := domain.SourceConfig{InformationSources: []domain.InformationSource{{
		ID: "market-news", Name: "财经资讯聚合", Type: domain.InformationSourceTypeMarketNews,
		Enabled: true, MaxItems: 2,
	}}}
	holdings := []domain.Holding{{Code: "600519", Name: "贵州茅台", Amount: 1}}

	results := c.Collect(context.Background(), config, domain.AIConfig{}, holdings)
	if len(results) != 1 {
		t.Fatalf("expected 1 source result, got %d", len(results))
	}
	r := results[0]
	if r.Status != domain.SourceResultStatusSuccess {
		t.Fatalf("expected success, got %s (%s)", r.Status, r.Error)
	}
	// The holding-relevant item must be present and appear first.
	if !strings.Contains(r.Summary, "贵州茅台发布公告") {
		t.Fatalf("expected holding-relevant headline in summary:\n%s", r.Summary)
	}
	first := strings.SplitN(r.Summary, "\n", 2)[0]
	if !strings.Contains(first, "贵州茅台发布公告") {
		t.Fatalf("expected relevant item ranked first, got first line: %s", first)
	}
	if !strings.Contains(r.Title, "与持仓相关") {
		t.Fatalf("expected title to note relevance count, got %s", r.Title)
	}
}

func TestCollectMarketNews_SkipsWhenNoReader(t *testing.T) {
	c := NewCollector(CollectorArgs{})
	config := domain.SourceConfig{InformationSources: []domain.InformationSource{{
		ID: "market-news", Name: "财经资讯聚合", Type: domain.InformationSourceTypeMarketNews, Enabled: true,
	}}}
	results := c.Collect(context.Background(), config, domain.AIConfig{}, nil)
	if len(results) != 1 || results[0].Status != domain.SourceResultStatusSkipped {
		t.Fatalf("expected skipped result when no news reader, got %+v", results)
	}
}

func TestFirstLine(t *testing.T) {
	long := strings.Repeat("这是一段没有句号的中文文本", 10) // 130 runes, no terminator
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"ascii period", "First sentence. Second one.", "First sentence"},
		{"chinese period", "央行今日开展逆回购操作。市场流动性充裕", "央行今日开展逆回购操作"},
		{"question mark", "什么是ETF？一种基金", "什么是ETF"},
		{"no terminator short", "简短标题", "简短标题"},
		{"no terminator long capped", long, string([]rune(long)[:60])},
		{"empty", "", ""},
	}
	for _, c := range cases {
		if got := firstLine(c.in); got != c.want {
			t.Errorf("%s: firstLine(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestCollectorRefusesRedirectToPrivateHost(t *testing.T) {
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("internal secret"))
	}))
	defer private.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, private.URL, http.StatusFound)
	}))
	defer redirector.Close()

	c := NewCollector(CollectorArgs{})
	config := domain.SourceConfig{InformationSources: []domain.InformationSource{{
		ID: "web", Name: "web", Type: domain.InformationSourceTypeWebURL, URL: redirector.URL, Enabled: true,
	}}}
	results := c.Collect(context.Background(), config, domain.AIConfig{}, nil)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	// A redirect to a private/loopback host must be refused, not followed and summarized.
	if results[0].Status != domain.SourceResultStatusFailed {
		t.Fatalf("expected redirect to a private host to fail, got %+v", results[0])
	}
}

func TestSummarizeText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"strips tags and collapses whitespace", "<p>hello   world</p>", 100, "hello world"},
		{"unescapes html entities", "a &amp; b", 100, "a & b"},
		{"truncates by rune with an ellipsis", "一二三四五", 3, "一二三..."},
		{"empty stays empty", "", 10, ""},
	}
	for _, c := range cases {
		if got := summarizeText(c.in, c.max); got != c.want {
			t.Errorf("%s: summarizeText(%q, %d) = %q, want %q", c.name, c.in, c.max, got, c.want)
		}
	}
}
