package application

import (
	"context"
	"log"

	"market-backend/internal/domain"
)

// MarketContextProvider supplies the day's sector money-flow snapshot fed to
// the AI recommendation prompts. Optional everywhere it appears (nil-safe).
type MarketContextProvider interface {
	SectorFlows(ctx context.Context) (domain.MarketContext, error)
}

// IndexCloseSource yields an index's daily closes, oldest first
// (marketdata.CachingIndexHistory).
//
// Its own narrow interface rather than a method on MarketContextProvider: the
// two answer different upstreams, and one of them failing must not take the
// other's signal down with it.
type IndexCloseSource interface {
	DailyCloses(ctx context.Context, symbol string, bars int) ([]domain.IndexClose, error)
}

// marketPositionBars is how much history the broad-market position is read over:
// about a year of trading. It is also what the performance page's benchmark
// curve asks for, so the two share one cache entry.
const marketPositionBars = 250

/*
loadMarketContext assembles what the prompts get to say about the market today.

Each half degrades to a warning rather than failing the run, and separately: a
recommendation without the day's money flows is still worth having, one without
the market's position is still worth having, and the user has to know which
signal is missing rather than have the model improvise it. Returning nil for the
whole context because one of two upstreams was down is what would throw away the
half that answered.
*/
func loadMarketContext(ctx context.Context, flows MarketContextProvider, index IndexCloseSource) (*domain.MarketContext, []string) {
	var (
		mc       domain.MarketContext
		anything bool
		warnings []string
	)
	if flows != nil {
		if got, err := flows.SectorFlows(ctx); err != nil {
			warnings = append(warnings, "未获取到当日板块资金流向数据，本次建议不包含资金面信号")
		} else {
			mc, anything = got, true
		}
	}
	if index != nil {
		symbol := domain.DefaultBenchmarkCode
		name := symbol
		if b, ok := domain.LookupBenchmark(symbol); ok {
			name = b.Name
		}
		closes, err := index.DailyCloses(ctx, symbol, marketPositionBars)
		// Trimmed to the window this block is about. The cache hands back whatever
		// it holds once it reaches far enough, and the scorecard asks for a much
		// longer span off the same entry — so without this the drawdown and the
		// percentile would silently be measured over three years or one, depending
		// on which caller warmed the cache first.
		if len(closes) > marketPositionBars {
			closes = closes[len(closes)-marketPositionBars:]
		}
		if err != nil {
			warnings = append(warnings, "未获取到大盘指数行情，本次建议不包含大盘位置信号")
		} else if position, ok := domain.BuildIndexPosition(symbol, name, closes); ok {
			mc.Index, anything = &position, true
			// The prompts are told to cite as_of whenever they lean on this block.
			// With flows down, the index's own trading day is the only date the
			// context has, and leaving it blank would leave the citation unanswerable.
			if mc.AsOf == "" {
				mc.AsOf = position.Date
			}
		} else {
			warnings = append(warnings, "大盘指数历史过短，本次建议不包含大盘位置信号")
		}
	}
	if !anything {
		return nil, warnings
	}
	return &mc, warnings
}

// scorecardIndexBars is how much index history a scorecard needs: the longest
// window a reader can ask for is two years, plus a horizon of up to a year of
// trading bars on top. Asking once for the whole span means the scorecard, the
// market-position block and the performance page's benchmark curve all share one
// cached series.
const scorecardIndexBars = 800

// loadScorecardIndex reads the broad market's closes for a settlement to be
// measured against, or nil.
//
// Best-effort on purpose: an excess column that cannot be computed is absent on
// every row, which the scorecard's own caveat explains, and that is a better
// answer than failing a card whose accuracy figures are perfectly good.
func loadScorecardIndex(ctx context.Context, index IndexCloseSource) []domain.IndexClose {
	if index == nil {
		return nil
	}
	closes, err := index.DailyCloses(ctx, domain.DefaultBenchmarkCode, scorecardIndexBars)
	if err != nil {
		log.Printf("scorecard: index history: %v", err)
		return nil
	}
	return closes
}
