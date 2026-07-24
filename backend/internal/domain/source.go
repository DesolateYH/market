package domain

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

var ErrInvalidSourceConfig = errors.New("invalid source config")

type InformationSourceType string

const (
	InformationSourceTypeMarketQuote     InformationSourceType = "market_quote"
	InformationSourceTypeWebURL          InformationSourceType = "web_url"
	InformationSourceTypeRSSFeed         InformationSourceType = "rss_feed"
	InformationSourceTypeOpenAIWebSearch InformationSourceType = "openai_web_search"
	// InformationSourceTypeMarketNews draws from the locally-cached financial-news
	// feed (the 财经资讯 aggregation). No URL/Query needed — it reads news_item and
	// filters by relevance to the portfolio holdings.
	InformationSourceTypeMarketNews InformationSourceType = "market_news"
)

type SourceResultStatus string

const (
	SourceResultStatusSuccess SourceResultStatus = "success"
	SourceResultStatusSkipped SourceResultStatus = "skipped"
	SourceResultStatusFailed  SourceResultStatus = "failed"
)

type SourceConfig struct {
	MarketQuotesEnabled bool                `json:"market_quotes_enabled"`
	InformationSources  []InformationSource `json:"information_sources"`
}

type InformationSource struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	Type           InformationSourceType `json:"type"`
	Enabled        bool                  `json:"enabled"`
	URL            string                `json:"url,omitempty"`
	Query          string                `json:"query,omitempty"`
	Priority       int                   `json:"priority,omitempty"`
	MaxItems       int                   `json:"max_items,omitempty"`
	TimeoutSeconds int                   `json:"timeout_seconds,omitempty"`
}

func (s InformationSource) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return fmt.Errorf("%w: source id is required", ErrInvalidSourceConfig)
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("%w: source name is required", ErrInvalidSourceConfig)
	}

	switch s.Type {
	case InformationSourceTypeMarketQuote, InformationSourceTypeMarketNews:
		return nil
	case InformationSourceTypeWebURL, InformationSourceTypeRSSFeed:
		return validatePublicURL(s.URL)
	case InformationSourceTypeOpenAIWebSearch:
		if strings.TrimSpace(s.Query) == "" {
			return fmt.Errorf("%w: web search query is required", ErrInvalidSourceConfig)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported source type %q", ErrInvalidSourceConfig, s.Type)
	}
}

// Validate checks every information source and rejects duplicate IDs. Used at
// save time so invalid config is refused up front rather than silently skipped
// during analysis.
func (c SourceConfig) Validate() error {
	seen := make(map[string]bool, len(c.InformationSources))
	for _, s := range c.InformationSources {
		if err := s.Validate(); err != nil {
			return err
		}
		if seen[s.ID] {
			return fmt.Errorf("%w: duplicate source id %q", ErrInvalidSourceConfig, s.ID)
		}
		seen[s.ID] = true
	}
	return nil
}

func DefaultSourceConfig() SourceConfig {
	return SourceConfig{
		MarketQuotesEnabled: true,
		InformationSources: []InformationSource{
			{
				ID:             "market-news",
				Name:           "财经资讯聚合",
				Type:           InformationSourceTypeMarketNews,
				Enabled:        true,
				Priority:       5,
				MaxItems:       8,
				TimeoutSeconds: 5,
			},
			{
				ID:             "openai-web-search",
				Name:           "OpenAI 联网搜索",
				Type:           InformationSourceTypeOpenAIWebSearch,
				Enabled:        true,
				Query:          "持仓相关的最新行业动态、公司公告与宏观政策影响",
				Priority:       20,
				MaxItems:       5,
				TimeoutSeconds: 20,
			},
		},
	}
}

type SourceResult struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Type        InformationSourceType `json:"type"`
	Status      SourceResultStatus    `json:"status"`
	URL         string                `json:"url,omitempty"`
	Title       string                `json:"title,omitempty"`
	Summary     string                `json:"summary,omitempty"`
	PublishedAt string                `json:"published_at,omitempty"`
	FetchedAt   time.Time             `json:"fetched_at"`
	Error       string                `json:"error,omitempty"`
}

// ValidatePublicURL reports whether rawURL is an http(s) URL that does not
// point at a private/loopback/link-local address. Exported so the fetch layer
// can re-check redirect targets (not just the originally configured URL).
func ValidatePublicURL(rawURL string) error { return validatePublicURL(rawURL) }

func validatePublicURL(rawURL string) error {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsedURL.Hostname() == "" {
		return fmt.Errorf("%w: invalid source url", ErrInvalidSourceConfig)
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return fmt.Errorf("%w: only http and https urls are allowed", ErrInvalidSourceConfig)
	}

	host := parsedURL.Hostname()
	ip := net.ParseIP(host)
	if ip != nil && !isPublicIP(ip) {
		return fmt.Errorf("%w: private urls are not allowed", ErrInvalidSourceConfig)
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return fmt.Errorf("%w: private urls are not allowed", ErrInvalidSourceConfig)
	}

	return nil
}

func isPublicIP(ip net.IP) bool {
	return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsUnspecified()
}
