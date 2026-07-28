package domain

import (
	"strings"
	"testing"
)

func TestNameLengthIsBounded(t *testing.T) {
	long := strings.Repeat("啊", MaxNameRunes+1)
	atLimit := strings.Repeat("啊", MaxNameRunes)

	if err := ValidatePortfolioName(long); err == nil {
		t.Fatal("a 10k-character portfolio name should be rejected")
	}
	if err := ValidatePortfolioName(atLimit); err != nil {
		t.Fatalf("a name at the limit must be accepted: %v", err)
	}

	rule := AlertRule{
		PortfolioID: "p1", Name: long, Metric: MetricPortfolioPricePct,
		Comparator: ComparatorLT, Channels: []string{"inapp"},
	}
	if err := ValidateAlertRule(rule); err == nil {
		t.Fatal("an over-long alert name should be rejected")
	}

	tpl := ReportTemplate{Name: long, OutputFormat: ReportFormatMarkdown, PortfolioIDs: []string{"p1"}}
	if err := ValidateReportTemplate(tpl); err == nil {
		t.Fatal("an over-long template name should be rejected")
	}
}

func TestPortfolioDescriptionIsBounded(t *testing.T) {
	if err := ValidatePortfolioDescription(strings.Repeat("x", MaxDescriptionRunes+1)); err == nil {
		t.Fatal("an over-long description should be rejected")
	}
	if err := ValidatePortfolioDescription(strings.Repeat("x", MaxDescriptionRunes)); err != nil {
		t.Fatalf("a description at the limit must be accepted: %v", err)
	}
}

func TestHoldingFieldsAreBounded(t *testing.T) {
	if _, err := NormalizeHolding(Holding{Code: strings.Repeat("A", MaxCodeRunes+1), Amount: 1}); err == nil {
		t.Fatal("an over-long code should be rejected")
	}
	if _, err := NormalizeHolding(Holding{Code: "AAPL", Name: strings.Repeat("名", MaxNameRunes+1), Amount: 1}); err == nil {
		t.Fatal("an over-long holding name should be rejected")
	}
	if _, err := NormalizeHolding(Holding{Code: "AAPL", Name: "苹果", Amount: 1}); err != nil {
		t.Fatalf("a normal holding must still be accepted: %v", err)
	}
}

func TestHoldingAmountMessageSpeaksTheUILanguage(t *testing.T) {
	_, err := NormalizeHolding(Holding{Code: "AAPL", Amount: 0})
	if err == nil || !strings.Contains(err.Error(), "金额") {
		t.Fatalf("err = %v, want a Chinese message like the rest of the form", err)
	}
}
