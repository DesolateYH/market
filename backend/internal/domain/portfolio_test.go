package domain_test

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestNewHoldingNormalizesCodeAndRejectsInvalidAmount(t *testing.T) {
	holding, err := domain.NewHolding("  aapl  ", 1200.50)
	if err != nil {
		t.Fatalf("expected valid holding, got error: %v", err)
	}

	if holding.Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", holding.Code)
	}
	if holding.Amount != 1200.50 {
		t.Fatalf("expected amount 1200.50, got %f", holding.Amount)
	}

	_, err = domain.NewHolding("005827", 0)
	if err == nil || !strings.Contains(err.Error(), "amount") {
		t.Fatalf("expected amount validation error, got %v", err)
	}
}

func TestNormalizeCodeConvertsShanghaiSuffixForTuShare(t *testing.T) {
	code := domain.NormalizeTuShareCode("600519.SS")
	if code != "600519.SH" {
		t.Fatalf("expected 600519.SH, got %q", code)
	}
}
