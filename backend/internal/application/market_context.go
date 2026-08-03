package application

import (
	"context"

	"market-backend/internal/domain"
)

// MarketContextProvider supplies the day's sector money-flow snapshot fed to
// the AI recommendation prompts. Optional everywhere it appears (nil-safe).
type MarketContextProvider interface {
	SectorFlows(ctx context.Context) (domain.MarketContext, error)
}

// loadMarketContext fetches the sector-flow snapshot, degrading to nil plus a
// warning instead of failing the run: a recommendation without 资金面 signal
// is still useful, but the user must know the signal is missing rather than
// have the AI improvise one.
func loadMarketContext(ctx context.Context, flows MarketContextProvider) (*domain.MarketContext, []string) {
	if flows == nil {
		return nil, nil
	}
	mc, err := flows.SectorFlows(ctx)
	if err != nil {
		return nil, []string{"未获取到当日板块资金流向数据，本次建议不包含资金面信号"}
	}
	return &mc, nil
}
