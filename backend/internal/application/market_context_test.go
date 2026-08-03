package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeMarketFlows struct {
	mc  domain.MarketContext
	err error
}

func (f fakeMarketFlows) SectorFlows(_ context.Context) (domain.MarketContext, error) {
	return f.mc, f.err
}

func TestLoadMarketContextNilProviderMeansNoContextNoWarning(t *testing.T) {
	mc, warnings := loadMarketContext(context.Background(), nil)
	if mc != nil || len(warnings) != 0 {
		t.Fatalf("expected nil/none, got %+v %v", mc, warnings)
	}
}

func TestLoadMarketContextPassesThroughTheSnapshot(t *testing.T) {
	flows := fakeMarketFlows{mc: domain.MarketContext{AsOf: "2026-07-31 14:30", TopInflows: []domain.SectorFlow{{Name: "电子", MainInflowYi: 222.06}}}}
	mc, warnings := loadMarketContext(context.Background(), flows)
	if mc == nil || mc.AsOf != "2026-07-31 14:30" || len(mc.TopInflows) != 1 {
		t.Fatalf("unexpected context: %+v", mc)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
}

func TestLoadMarketContextDegradesToAWarningOnFailure(t *testing.T) {
	mc, warnings := loadMarketContext(context.Background(), fakeMarketFlows{err: errors.New("upstream down")})
	if mc != nil {
		t.Fatalf("a failed fetch must not produce a context: %+v", mc)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected exactly one warning, got %v", warnings)
	}
}
