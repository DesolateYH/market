package domain_test

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestInformationSourceRejectsPrivateURLs(t *testing.T) {
	source := domain.InformationSource{
		ID:      "local",
		Name:    "Localhost",
		Type:    domain.InformationSourceTypeWebURL,
		Enabled: true,
		URL:     "http://127.0.0.1/private",
	}

	err := source.Validate()
	if err == nil || !strings.Contains(err.Error(), "private") {
		t.Fatalf("expected private URL validation error, got %v", err)
	}
}

func TestDefaultSourceConfigKeepsMarketQuotesEnabled(t *testing.T) {
	config := domain.DefaultSourceConfig()

	if !config.MarketQuotesEnabled {
		t.Fatalf("expected default market quotes to be enabled")
	}
	if len(config.InformationSources) == 0 {
		t.Fatalf("expected default preset information sources")
	}
}

func TestSourceConfigValidate(t *testing.T) {
	if err := domain.DefaultSourceConfig().Validate(); err != nil {
		t.Fatalf("default config should be valid: %v", err)
	}

	rssNoURL := domain.SourceConfig{InformationSources: []domain.InformationSource{
		{ID: "r", Name: "r", Type: domain.InformationSourceTypeRSSFeed, URL: ""},
	}}
	if err := rssNoURL.Validate(); err == nil {
		t.Fatal("expected error for rss source without url")
	}

	dup := domain.SourceConfig{InformationSources: []domain.InformationSource{
		{ID: "x", Name: "a", Type: domain.InformationSourceTypeMarketNews},
		{ID: "x", Name: "b", Type: domain.InformationSourceTypeMarketNews},
	}}
	if err := dup.Validate(); err == nil {
		t.Fatal("expected error for duplicate source id")
	}

	marketNews := domain.SourceConfig{InformationSources: []domain.InformationSource{
		{ID: "n", Name: "资讯", Type: domain.InformationSourceTypeMarketNews},
	}}
	if err := marketNews.Validate(); err != nil {
		t.Fatalf("market_news needs no url/query, should be valid: %v", err)
	}
}

func TestDefaultSourceConfigEnablesAtLeastOneValidSource(t *testing.T) {
	config := domain.DefaultSourceConfig()

	enabled := 0
	for _, source := range config.InformationSources {
		if !source.Enabled {
			continue
		}
		enabled++
		if err := source.Validate(); err != nil {
			t.Fatalf("enabled default source %q is invalid: %v", source.ID, err)
		}
	}
	if enabled == 0 {
		t.Fatalf("expected at least one enabled default information source")
	}
}
