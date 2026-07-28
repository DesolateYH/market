package source

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// maxSourceBodyBytes caps how much of an upstream response the collector will
// read, so a hostile/misbehaving source can't exhaust memory.
const maxSourceBodyBytes = 5 << 20

type WebSearcher interface {
	Search(ctx context.Context, source domain.InformationSource, config domain.AIConfig, portfolioDescriptors []string) domain.SourceResult
}

// NewsReader exposes the locally-cached financial news for the market_news source
// type. The repository.NewsRepository satisfies it.
type NewsReader interface {
	RecentNews(ctx context.Context, limit int) ([]domain.NewsItem, error)
}

type CollectorArgs struct {
	Timeout     time.Duration
	WebSearcher WebSearcher
	News        NewsReader
}

type Collector struct {
	client      *resty.Client
	timeout     time.Duration
	webSearcher WebSearcher
	news        NewsReader
}

func NewCollector(args CollectorArgs) Collector {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	// No client-level timeout: it would silently cap a source that asked for a
	// longer one. Every fetch carries its own deadline via requestCtx.
	client.SetResponseBodyLimit(maxSourceBodyBytes)
	// Re-validate every redirect hop against the public-URL guard so a public
	// source can't 3xx-redirect us into a private/loopback/link-local address.
	client.SetRedirectPolicy(resty.RedirectPolicyFunc(func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("stopped after 3 redirects")
		}
		return domain.ValidatePublicURL(req.URL.String())
	}))

	return Collector{
		client:      client,
		timeout:     timeout,
		webSearcher: args.WebSearcher,
		news:        args.News,
	}
}

func (c Collector) Collect(ctx context.Context, config domain.SourceConfig, aiConfig domain.AIConfig, holdings []domain.Holding) []domain.SourceResult {
	sources := append([]domain.InformationSource(nil), config.InformationSources...)
	sort.SliceStable(sources, func(i int, j int) bool {
		return sources[i].Priority < sources[j].Priority
	})

	// Descriptors prefer "name (code)" so the web search query is meaningful
	// (codes alone aren't searchable); fall back to the bare code when unnamed.
	descriptors := make([]string, 0, len(holdings))
	for _, holding := range holdings {
		if name := strings.TrimSpace(holding.Name); name != "" {
			descriptors = append(descriptors, fmt.Sprintf("%s (%s)", name, holding.Code))
		} else {
			descriptors = append(descriptors, holding.Code)
		}
	}

	results := make([]domain.SourceResult, 0, len(sources))
	for _, informationSource := range sources {
		if !informationSource.Enabled {
			continue
		}
		results = append(results, c.collectOne(ctx, informationSource, aiConfig, holdings, descriptors))
	}

	return results
}

func (c Collector) collectOne(ctx context.Context, informationSource domain.InformationSource, aiConfig domain.AIConfig, holdings []domain.Holding, descriptors []string) domain.SourceResult {
	result := domain.SourceResult{
		ID:        informationSource.ID,
		Name:      informationSource.Name,
		Type:      informationSource.Type,
		URL:       informationSource.URL,
		FetchedAt: time.Now().UTC(),
	}

	if err := informationSource.Validate(); err != nil {
		result.Status = domain.SourceResultStatusFailed
		result.Error = err.Error()
		return result
	}

	switch informationSource.Type {
	case domain.InformationSourceTypeWebURL:
		return c.fetchWebURL(ctx, informationSource, result)
	case domain.InformationSourceTypeRSSFeed:
		return c.fetchRSS(ctx, informationSource, result)
	case domain.InformationSourceTypeMarketNews:
		return c.fetchMarketNews(ctx, informationSource, holdings, result)
	case domain.InformationSourceTypeOpenAIWebSearch:
		if c.webSearcher == nil {
			result.Status = domain.SourceResultStatusSkipped
			result.Error = "OpenAI Web Search 未配置"
			return result
		}
		return c.webSearcher.Search(ctx, informationSource, aiConfig, descriptors)
	default:
		result.Status = domain.SourceResultStatusFailed
		result.Error = fmt.Sprintf("unsupported source type %s", informationSource.Type)
		return result
	}
}

// requestCtx bounds one fetch by the source's own 超时（秒）when it set one,
// falling back to the collector default. The per-source value is offered in
// 信息源设置 and validated, and until now nothing read it.
func (c Collector) requestCtx(ctx context.Context, informationSource domain.InformationSource) (context.Context, context.CancelFunc) {
	timeout := c.timeout
	if informationSource.TimeoutSeconds > 0 {
		timeout = time.Duration(informationSource.TimeoutSeconds) * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

func (c Collector) fetchWebURL(ctx context.Context, informationSource domain.InformationSource, result domain.SourceResult) domain.SourceResult {
	ctx, cancel := c.requestCtx(ctx, informationSource)
	defer cancel()
	resp, err := c.client.R().SetContext(ctx).Get(informationSource.URL)
	if err != nil {
		result.Status = domain.SourceResultStatusFailed
		result.Error = err.Error()
		return result
	}
	if resp.StatusCode() >= 400 {
		result.Status = domain.SourceResultStatusFailed
		result.Error = fmt.Sprintf("HTTP %d", resp.StatusCode())
		return result
	}

	text := summarizeText(string(resp.Body()), 1200)
	result.Status = domain.SourceResultStatusSuccess
	result.Title = firstLine(text)
	result.Summary = text
	return result
}

func (c Collector) fetchRSS(ctx context.Context, informationSource domain.InformationSource, result domain.SourceResult) domain.SourceResult {
	ctx, cancel := c.requestCtx(ctx, informationSource)
	defer cancel()
	resp, err := c.client.R().SetContext(ctx).Get(informationSource.URL)
	if err != nil {
		result.Status = domain.SourceResultStatusFailed
		result.Error = err.Error()
		return result
	}
	if resp.StatusCode() >= 400 {
		result.Status = domain.SourceResultStatusFailed
		result.Error = fmt.Sprintf("HTTP %d", resp.StatusCode())
		return result
	}

	var feed rssFeed
	if err := xml.Unmarshal(resp.Body(), &feed); err != nil {
		result.Status = domain.SourceResultStatusFailed
		result.Error = fmt.Sprintf("RSS 解析失败: %v", err)
		return result
	}

	maxItems := informationSource.MaxItems
	if maxItems <= 0 {
		maxItems = 3
	}
	items := feed.Channel.Items
	if len(items) > maxItems {
		items = items[:maxItems]
	}

	summaries := make([]string, 0, len(items))
	for _, item := range items {
		line := strings.TrimSpace(item.Title)
		if item.Description != "" {
			line += ": " + summarizeText(item.Description, 220)
		}
		summaries = append(summaries, line)
	}

	result.Status = domain.SourceResultStatusSuccess
	result.Title = feed.Channel.Title
	result.Summary = strings.Join(summaries, "\n")
	return result
}

// fetchMarketNews feeds the AI from the locally-cached financial news. It ranks
// the cached items by relevance to the holdings (holding name appearing in a
// headline/summary), then pads with the most-recent headlines as market backdrop.
func (c Collector) fetchMarketNews(ctx context.Context, informationSource domain.InformationSource, holdings []domain.Holding, result domain.SourceResult) domain.SourceResult {
	if c.news == nil {
		result.Status = domain.SourceResultStatusSkipped
		result.Error = "资讯缓存未接入"
		return result
	}
	maxItems := informationSource.MaxItems
	if maxItems <= 0 {
		maxItems = 8
	}
	pool := maxItems * 6
	if pool < 60 {
		pool = 60
	}
	if pool > 200 {
		pool = 200
	}
	items, err := c.news.RecentNews(ctx, pool)
	if err != nil {
		result.Status = domain.SourceResultStatusFailed
		result.Error = err.Error()
		return result
	}
	if len(items) == 0 {
		result.Status = domain.SourceResultStatusSkipped
		result.Error = "暂无缓存资讯"
		return result
	}

	// Holding-name tokens used for relevance matching (skip 1-char noise).
	tokens := make([]string, 0, len(holdings))
	for _, h := range holdings {
		name := strings.TrimSpace(h.Name)
		if len([]rune(name)) >= 2 {
			tokens = append(tokens, name)
		}
	}

	relevant := make([]domain.NewsItem, 0, maxItems)
	rest := make([]domain.NewsItem, 0, len(items))
	for _, it := range items {
		if len(tokens) > 0 && matchesAny(it.Title+" "+it.Summary, tokens) {
			relevant = append(relevant, it)
		} else {
			rest = append(rest, it)
		}
	}

	chosen := relevant
	if len(chosen) > maxItems {
		chosen = chosen[:maxItems]
	}
	for i := 0; len(chosen) < maxItems && i < len(rest); i++ {
		chosen = append(chosen, rest[i])
	}

	lines := make([]string, 0, len(chosen))
	for _, it := range chosen {
		line := fmt.Sprintf("[%s·%s] %s", it.SourceLabel, it.Category, strings.TrimSpace(it.Title))
		if s := strings.TrimSpace(it.Summary); s != "" {
			line += " — " + summarizeText(s, 120)
		}
		lines = append(lines, line)
	}

	result.Status = domain.SourceResultStatusSuccess
	result.Title = fmt.Sprintf("财经资讯聚合（%d 条，其中 %d 条与持仓相关）", len(chosen), len(relevant))
	result.Summary = strings.Join(lines, "\n")
	return result
}

func matchesAny(haystack string, tokens []string) bool {
	for _, t := range tokens {
		if strings.Contains(haystack, t) {
			return true
		}
	}
	return false
}

type rssFeed struct {
	Channel struct {
		Title string `xml:"title"`
		Items []struct {
			Title       string `xml:"title"`
			Description string `xml:"description"`
		} `xml:"item"`
	} `xml:"channel"`
}

var tagPattern = regexp.MustCompile(`<[^>]+>`)
var whitespacePattern = regexp.MustCompile(`\s+`)

func summarizeText(value string, maxRunes int) string {
	text := html.UnescapeString(tagPattern.ReplaceAllString(value, " "))
	text = strings.TrimSpace(whitespacePattern.ReplaceAllString(text, " "))
	runes := []rune(text)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "..."
	}
	return text
}

func firstLine(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	// Cut at the first sentence terminator. Chinese pages often have no ASCII
	// period, so splitting on "." alone turned the whole blob into the title.
	if i := strings.IndexAny(value, ".。!?！？\n"); i > 0 {
		if title := strings.TrimSpace(value[:i]); title != "" {
			return title
		}
	}
	// No usable terminator: cap the length so a long body isn't used verbatim.
	const maxTitleRunes = 60
	if runes := []rune(value); len(runes) > maxTitleRunes {
		return strings.TrimSpace(string(runes[:maxTitleRunes]))
	}
	return value
}
