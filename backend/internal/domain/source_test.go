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
