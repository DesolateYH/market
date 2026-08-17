//go:build live

package marketdata

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// One-off smoke against the real endpoint: go test -tags live -run TestLiveStockIndustry
//
// The ETF and the OTC fund code are in here because they are the two answers
// that are not an industry, and both come back as HTTP 200.
func TestLiveStockIndustry(t *testing.T) {
	p := NewStockIndustryProvider(StockIndustryArgs{Timeout: 15 * time.Second})
	for _, code := range []string{"600519", "000858", "300750", "688111"} {
		got, err := p.StockIndustry(context.Background(), code)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		t.Logf("%s %s → %s", got.Code, got.Name, got.Industry)
		if got.Code != code || got.Industry == "" {
			t.Fatalf("%s came back as %+v", code, got)
		}
	}

	if _, err := p.StockIndustry(context.Background(), "510300"); !errors.Is(err, domain.ErrUnclassifiedCode) {
		t.Fatalf("an index ETF should be unclassified, got %v", err)
	}
	if _, err := p.StockIndustry(context.Background(), "005827"); err == nil {
		t.Fatal("an OTC fund code is not on this board")
	}
}
