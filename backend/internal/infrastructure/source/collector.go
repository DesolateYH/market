package source

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

type WebSearcher interface {
	Search(ctx context.Context, source domain.InformationSource, config domain.AIConfig, portfolioCodes []string) domain.SourceResult
}

type CollectorArgs struct {
	Timeout     time.Duration
	WebSearcher WebSearcher
}

type Collector struct {
	client      *resty.Client
	webSearcher WebSearcher
}

func NewCollector(args CollectorArgs) Collector {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	client.SetRedirectPolicy(resty.FlexibleRedirectPolicy(3))

	return Collector{
		client:      client,
		webSearcher: args.WebSearcher,
	}
}

func (c Collector) Collect(ctx context.Context, config domain.SourceConfig, aiConfig domain.AIConfig, holdings []domain.Holding) []domain.SourceResult {
	sources := append([]domain.InformationSource(nil), config.InformationSources...)
	sort.SliceStable(sources, func(i int, j int) bool {
		return sources[i].Priority < sources[j].Priority
	})

	portfolioCodes := make([]string, 0, len(holdings))
	for _, holding := range holdings {
		portfolioCodes = append(portfolioCodes, holding.Code)
	}

	results := make([]domain.SourceResult, 0, len(sources))
	for _, informationSource := range sources {
		if !informationSource.Enabled {
			continue
		}
		results = append(results, c.collectOne(ctx, informationSource, aiConfig, portfolioCodes))
	}

	return results
}

func (c Collector) collectOne(ctx context.Context, informationSource domain.InformationSource, aiConfig domain.AIConfig, portfolioCodes []string) domain.SourceResult {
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
	case domain.InformationSourceTypeOpenAIWebSearch:
		if c.webSearcher == nil {
			result.Status = domain.SourceResultStatusSkipped
			result.Error = "OpenAI Web Search 未配置"
			return result
		}
		return c.webSearcher.Search(ctx, informationSource, aiConfig, portfolioCodes)
	default:
		result.Status = domain.SourceResultStatusFailed
		result.Error = fmt.Sprintf("unsupported source type %s", informationSource.Type)
		return result
	}
}

func (c Collector) fetchWebURL(ctx context.Context, informationSource domain.InformationSource, result domain.SourceResult) domain.SourceResult {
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
	if value == "" {
		return ""
	}
	lines := strings.Split(value, ".")
	return strings.TrimSpace(lines[0])
}
