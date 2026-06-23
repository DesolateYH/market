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
	case InformationSourceTypeMarketQuote:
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

func DefaultSourceConfig() SourceConfig {
	return SourceConfig{
		MarketQuotesEnabled: true,
		InformationSources: []InformationSource{
			{
				ID:             "wallstreetcn-news",
				Name:           "华尔街见闻",
				Type:           InformationSourceTypeRSSFeed,
				Enabled:        true,
				URL:            "https://dedicated.wallstreetcn.com/rss.xml",
				Priority:       5,
				MaxItems:       5,
				TimeoutSeconds: 10,
			},
			{
				ID:             "macro-news",
				Name:           "宏观新闻",
				Type:           InformationSourceTypeWebURL,
				Enabled:        false,
				URL:            "https://www.reuters.com/markets/",
				Priority:       10,
				MaxItems:       3,
				TimeoutSeconds: 8,
			},
			{
				ID:             "openai-web-search",
				Name:           "OpenAI Web Search",
				Type:           InformationSourceTypeOpenAIWebSearch,
				Enabled:        false,
				Query:          "latest market news for portfolio holdings",
				Priority:       20,
				MaxItems:       5,
				TimeoutSeconds: 15,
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
