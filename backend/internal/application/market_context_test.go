package application

import (
	"context"
	"errors"
	"testing"
	"time"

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
	mc, warnings := loadMarketContext(context.Background(), nil, nil)
	if mc != nil || len(warnings) != 0 {
		t.Fatalf("expected nil/none, got %+v %v", mc, warnings)
	}
}

func TestLoadMarketContextPassesThroughTheSnapshot(t *testing.T) {
	flows := fakeMarketFlows{mc: domain.MarketContext{AsOf: "2026-07-31 14:30", TopInflows: []domain.SectorFlow{{Name: "电子", MainInflowYi: 222.06}}}}
	mc, warnings := loadMarketContext(context.Background(), flows, nil)
	if mc == nil || mc.AsOf != "2026-07-31 14:30" || len(mc.TopInflows) != 1 {
		t.Fatalf("unexpected context: %+v", mc)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
}

func TestLoadMarketContextDegradesToAWarningOnFailure(t *testing.T) {
	mc, warnings := loadMarketContext(context.Background(), fakeMarketFlows{err: errors.New("upstream down")}, nil)
	if mc != nil {
		t.Fatalf("a failed fetch must not produce a context: %+v", mc)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected exactly one warning, got %v", warnings)
	}
}

type fakeIndexCloses struct {
	closes []domain.IndexClose
	err    error
	symbol string
	bars   int
}

func (f *fakeIndexCloses) DailyCloses(_ context.Context, symbol string, bars int) ([]domain.IndexClose, error) {
	f.symbol, f.bars = symbol, bars
	return f.closes, f.err
}

// A year of rising closes, so the position it produces is unambiguous.
func risingIndexCloses(n int) []domain.IndexClose {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]domain.IndexClose, 0, n)
	value := 3000.0
	for i := 0; i < n; i++ {
		out = append(out, domain.IndexClose{Date: day.AddDate(0, 0, i), Close: value})
		value *= 1.001
	}
	return out
}

func TestLoadMarketContextAttachesTheMarketPosition(t *testing.T) {
	index := &fakeIndexCloses{closes: risingIndexCloses(260)}
	mc, warnings := loadMarketContext(context.Background(),
		fakeMarketFlows{mc: domain.MarketContext{AsOf: "2026-08-31 14:30"}}, index)

	if mc == nil || mc.Index == nil {
		t.Fatalf("大盘位置没有挂上去: %+v", mc)
	}
	if mc.Index.Symbol != domain.DefaultBenchmarkCode {
		t.Fatalf("index symbol = %q, want %q", mc.Index.Symbol, domain.DefaultBenchmarkCode)
	}
	// The name is looked up, not passed through as the symbol: the prompt reads it.
	if mc.Index.Name != "沪深300" {
		t.Fatalf("index name = %q", mc.Index.Name)
	}
	if index.bars != marketPositionBars {
		t.Fatalf("asked for %d bars, want %d — the benchmark curve caches that window", index.bars, marketPositionBars)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
}

/*
The two halves fail apart.

They are two upstreams answering two different questions, and returning nil for
the whole context because one of them was down throws away the half that
answered — which is exactly what the old single-provider shape did.
*/
func TestLoadMarketContextKeepsTheHalfThatAnswered(t *testing.T) {
	// Flows down, index up.
	mc, warnings := loadMarketContext(context.Background(),
		fakeMarketFlows{err: errors.New("upstream down")},
		&fakeIndexCloses{closes: risingIndexCloses(260)})
	if mc == nil || mc.Index == nil {
		t.Fatalf("资金流挂了不该丢掉大盘位置: %+v", mc)
	}
	if len(warnings) != 1 {
		t.Fatalf("缺的那半要说出来，得到 %v", warnings)
	}
	// as_of is what the prompts are told to cite. With flows down, the index's own
	// trading day is the only date the context has.
	if mc.AsOf != mc.Index.Date {
		t.Fatalf("as_of = %q, want the index date %q", mc.AsOf, mc.Index.Date)
	}

	// Index down, flows up.
	mc, warnings = loadMarketContext(context.Background(),
		fakeMarketFlows{mc: domain.MarketContext{AsOf: "2026-08-31 14:30", TopInflows: []domain.SectorFlow{{Name: "电子"}}}},
		&fakeIndexCloses{err: errors.New("index down")})
	if mc == nil || len(mc.TopInflows) != 1 {
		t.Fatalf("大盘挂了不该丢掉资金流: %+v", mc)
	}
	if mc.Index != nil {
		t.Fatalf("取不到就该是缺失，而不是一个空位置: %+v", mc.Index)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one warning, got %v", warnings)
	}
	// And the flows' own timestamp is not overwritten.
	if mc.AsOf != "2026-08-31 14:30" {
		t.Fatalf("as_of = %q", mc.AsOf)
	}
}

// A series too short to place the market is a missing signal, not a flat one.
func TestLoadMarketContextWarnsWhenTheSeriesIsTooShort(t *testing.T) {
	mc, warnings := loadMarketContext(context.Background(), nil,
		&fakeIndexCloses{closes: risingIndexCloses(1)})
	if mc != nil {
		t.Fatalf("没有任何信号时不该产出一个空 context: %+v", mc)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one warning, got %v", warnings)
	}
}
