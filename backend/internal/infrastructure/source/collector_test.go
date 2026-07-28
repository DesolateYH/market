package source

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

func TestFetchWebURL_SummarisesTheBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "  央行降准点评\n\n正文第一段，讲了很多内容。  ")
	}))
	defer srv.Close()

	c := NewCollector(CollectorArgs{Timeout: 2 * time.Second})
	src := domain.InformationSource{ID: "s1", Name: "网页", Type: domain.InformationSourceTypeWebURL, URL: srv.URL}
	got := c.fetchWebURL(context.Background(), src, domain.SourceResult{ID: src.ID})

	if got.Status != domain.SourceResultStatusSuccess {
		t.Fatalf("status=%q err=%q", got.Status, got.Error)
	}
	if !strings.Contains(got.Summary, "央行降准点评") || got.Title == "" {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestFetchWebURL_ReportsAnUpstreamStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	c := NewCollector(CollectorArgs{Timeout: 2 * time.Second})
	src := domain.InformationSource{ID: "s1", Type: domain.InformationSourceTypeWebURL, URL: srv.URL}
	got := c.fetchWebURL(context.Background(), src, domain.SourceResult{ID: src.ID})

	if got.Status != domain.SourceResultStatusFailed || !strings.Contains(got.Error, "403") {
		t.Fatalf("expected a failed result naming the status, got %+v", got)
	}
}

func TestFetchWebURL_ReportsAnUnreachableHost(t *testing.T) {
	c := NewCollector(CollectorArgs{Timeout: time.Second})
	src := domain.InformationSource{ID: "s1", Type: domain.InformationSourceTypeWebURL, URL: "http://127.0.0.1:1/nope"}
	got := c.fetchWebURL(context.Background(), src, domain.SourceResult{ID: src.ID})

	if got.Status != domain.SourceResultStatusFailed || got.Error == "" {
		t.Fatalf("expected a failed result with a reason, got %+v", got)
	}
}

func TestFetchRSS_TakesTheFirstItemsAndTheirDescriptions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><rss><channel><title>某财经 RSS</title>
			<item><title>第一条</title><description>描述一</description></item>
			<item><title>第二条</title><description>描述二</description></item>
			<item><title>第三条</title><description>描述三</description></item>
		</channel></rss>`)
	}))
	defer srv.Close()

	c := NewCollector(CollectorArgs{Timeout: 2 * time.Second})
	src := domain.InformationSource{ID: "s1", Type: domain.InformationSourceTypeRSSFeed, URL: srv.URL, MaxItems: 2}
	got := c.fetchRSS(context.Background(), src, domain.SourceResult{ID: src.ID})

	if got.Status != domain.SourceResultStatusSuccess || got.Title != "某财经 RSS" {
		t.Fatalf("unexpected result: %+v", got)
	}
	if !strings.Contains(got.Summary, "第一条: 描述一") || !strings.Contains(got.Summary, "第二条") {
		t.Fatalf("expected the first two items, got %q", got.Summary)
	}
	if strings.Contains(got.Summary, "第三条") {
		t.Fatalf("max_items not honoured: %q", got.Summary)
	}
}

func TestFetchRSS_ReportsAParseFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "definitely not xml <<<")
	}))
	defer srv.Close()

	c := NewCollector(CollectorArgs{Timeout: 2 * time.Second})
	src := domain.InformationSource{ID: "s1", Type: domain.InformationSourceTypeRSSFeed, URL: srv.URL}
	got := c.fetchRSS(context.Background(), src, domain.SourceResult{ID: src.ID})

	if got.Status != domain.SourceResultStatusFailed || !strings.Contains(got.Error, "RSS 解析失败") {
		t.Fatalf("expected a parse failure, got %+v", got)
	}
}

func TestCollectOne_RejectsAnInvalidSourceBeforeFetching(t *testing.T) {
	c := NewCollector(CollectorArgs{Timeout: time.Second})
	// A web source with no URL never reaches the network.
	src := domain.InformationSource{ID: "s1", Name: "网页", Type: domain.InformationSourceTypeWebURL, Enabled: true}
	got := c.collectOne(context.Background(), src, domain.AIConfig{}, nil, nil)

	if got.Status != domain.SourceResultStatusFailed || got.Error == "" {
		t.Fatalf("expected validation to fail the source, got %+v", got)
	}
}

func TestCollectOne_SkipsWebSearchWithoutASearcher(t *testing.T) {
	c := NewCollector(CollectorArgs{Timeout: time.Second})
	src := domain.InformationSource{
		ID: "s1", Name: "联网搜索", Type: domain.InformationSourceTypeOpenAIWebSearch,
		Enabled: true, Query: "持仓相关动态",
	}
	got := c.collectOne(context.Background(), src, domain.AIConfig{}, nil, nil)

	if got.Status != domain.SourceResultStatusSkipped || !strings.Contains(got.Error, "未配置") {
		t.Fatalf("expected a skipped result, got %+v", got)
	}
}

// 信息源设置页 lets you set a per-source 超时（秒）, it is validated and stored,
// and nothing read it: every fetch shared one client-level timeout. A source
// given a longer timeout than the collector default was still cut off at the
// default.
func TestFetchHonoursThePerSourceTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		fmt.Fprint(w, "行情摘要正文")
	}))
	defer slow.Close()

	c := NewCollector(CollectorArgs{Timeout: 50 * time.Millisecond})
	src := domain.InformationSource{
		ID: "s1", Name: "慢站点", Type: domain.InformationSourceTypeWebURL,
		Enabled: true, URL: slow.URL, TimeoutSeconds: 2,
	}

	got := c.fetchWebURL(context.Background(), src, domain.SourceResult{ID: src.ID})
	if got.Status != domain.SourceResultStatusSuccess {
		t.Fatalf("the source asked for 2s and the fetch took 200ms: %s (%s)", got.Status, got.Error)
	}

	// Without its own timeout the collector default still applies.
	src.TimeoutSeconds = 0
	got = c.fetchWebURL(context.Background(), src, domain.SourceResult{ID: src.ID})
	if got.Status != domain.SourceResultStatusFailed {
		t.Fatalf("expected the 50ms default to cut this off, got %s", got.Status)
	}
}
