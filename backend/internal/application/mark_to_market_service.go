package application

import (
	"context"

	"market-backend/internal/domain"
)

// MarkQuoteBatch resolves several quotes at once (application.QuoteBatchService).
type MarkQuoteBatch interface {
	Quotes(ctx context.Context, userID string, codes []string) (map[string]domain.AssetQuote, []string)
}

// WithQuotes enables the mark-to-market preview and apply.
//
// Optional: without it the endpoints report that they cannot price anything rather
// than silently doing nothing, and every existing construction of this service keeps
// working.
func (s *TradeService) WithQuotes(quotes MarkQuoteBatch) *TradeService {
	s.markQuotes = quotes
	return s
}

// WithSnapshots keeps today's recorded value in step with a mark-to-market write.
func (s *TradeService) WithSnapshots(snapshots TodaySnapshotRecorder) *TradeService {
	s.markSnapshots = snapshots
	return s
}

// MarkToMarketView is what every holding in a book would be worth right now.
type MarkToMarketView struct {
	Suggestions []domain.MarkSuggestion `json:"suggestions"`
	// Skipped is every holding that could not be valued, with the reason. Each
	// holding appears in exactly one of the two lists: one silently in neither would
	// leave a book that is part fresh and part months old, looking uniformly current.
	Skipped []domain.MarkSkip `json:"skipped"`
	// AsOfNote names the prices behind the numbers, e.g. 按2026-08-19的净值. It is
	// the thing the reader has to see before accepting them.
	AsOfNote string `json:"as_of_note,omitempty"`
	// Changed counts the suggestions that would actually move a number, so the UI
	// can say "3 处会变" rather than making the reader diff twelve rows by eye.
	Changed int `json:"changed"`
	// Note explains an empty result, so "nothing to update" is never confused with
	// "this feature is not available here".
	Note string `json:"note,omitempty"`
}

// MarkToMarketPreview works out what the book is worth at current prices.
//
// Read-only on purpose: this rewrites numbers the user typed in, so they see the
// before and after first. The share counts come from the trade ledger — the one
// place in the app that knows how much of something is held rather than what it was
// worth on the day someone last looked.
func (s *TradeService) MarkToMarketPreview(ctx context.Context, userID, portfolioID string) (MarkToMarketView, error) {
	portfolio, suggestions, skipped, err := s.markToMarket(ctx, userID, portfolioID)
	if err != nil {
		return MarkToMarketView{}, err
	}
	view := MarkToMarketView{
		Suggestions: suggestions,
		Skipped:     skipped,
		AsOfNote:    domain.AsOfNote(suggestions),
	}
	for _, suggestion := range suggestions {
		if suggestion.Material() {
			view.Changed++
		}
	}
	switch {
	case len(portfolio.Holdings) == 0:
		view.Note = "这本账里还没有持仓。"
	case s.markQuotes == nil:
		view.Note = "本服务没有配置行情源，无法按行情估值。"
	case len(suggestions) == 0:
		view.Note = "没有一个持仓能按行情估值——需要先在交易流水里记录买入份额。"
	case view.Changed == 0:
		view.Note = "金额都已经是最新行情的价了，没有需要改的。"
	}
	return view, nil
}

// MarkToMarketResult is what an apply actually did.
type MarkToMarketResult struct {
	Applied  int                     `json:"applied"`
	Changes  []domain.MarkSuggestion `json:"changes"`
	Skipped  []domain.MarkSkip       `json:"skipped"`
	AsOfNote string                  `json:"as_of_note,omitempty"`
}

// ApplyMarkToMarket writes the current-price value onto each holding it can value.
//
// It overwrites amounts the user typed in, which is the point, so it only ever
// touches the holdings it can actually price and reports every one it left alone.
// 持有收益 is rewritten alongside, because it is 金额 − 成本 everywhere else in the
// app and leaving the old value would put two disagreeing numbers on one row.
func (s *TradeService) ApplyMarkToMarket(ctx context.Context, userID, portfolioID string) (MarkToMarketResult, error) {
	portfolio, suggestions, skipped, err := s.markToMarket(ctx, userID, portfolioID)
	if err != nil {
		return MarkToMarketResult{}, err
	}

	byCode := make(map[string]domain.MarkSuggestion, len(suggestions))
	for _, suggestion := range suggestions {
		if suggestion.Material() {
			byCode[domain.NormalizeCode(suggestion.Code)] = suggestion
		}
	}

	result := MarkToMarketResult{
		Changes:  []domain.MarkSuggestion{},
		Skipped:  skipped,
		AsOfNote: domain.AsOfNote(suggestions),
	}
	holdings := make([]domain.Holding, len(portfolio.Holdings))
	copy(holdings, portfolio.Holdings)
	for i := range holdings {
		suggestion, ok := byCode[domain.NormalizeCode(holdings[i].Code)]
		if !ok {
			continue
		}
		holdings[i].Amount = suggestion.Amount
		if holdings[i].CostAmount > 0 {
			// Only where a cost exists: computing a gain against a zero cost would
			// report the whole position as profit.
			holdings[i].HoldingGain = domainAmountRound(suggestion.Amount - holdings[i].CostAmount)
		}
		result.Changes = append(result.Changes, suggestion)
		result.Applied++
	}

	// Nothing to write means no write: an operation that changed nothing should not
	// move the portfolio's updated_at, which is exactly the signal the dashboard
	// uses to say how fresh the amounts are.
	if result.Applied == 0 {
		return result, nil
	}
	portfolio.Holdings = holdings
	if err := s.portfolios.Update(ctx, userID, portfolio); err != nil {
		return MarkToMarketResult{}, err
	}
	// The amounts just moved, so today's recorded value is stale by exactly the delta
	// the user was shown.
	refreshTodaySnapshot(ctx, s.markSnapshots, userID, portfolioID)
	return result, nil
}

// markToMarket is the shared read: the book, its ledger share counts, and a quote
// for each code.
func (s *TradeService) markToMarket(
	ctx context.Context, userID, portfolioID string,
) (domain.Portfolio, []domain.MarkSuggestion, []domain.MarkSkip, error) {
	portfolio, err := s.portfolios.Get(ctx, userID, portfolioID)
	if err != nil {
		return domain.Portfolio{}, nil, nil, ErrPortfolioNotFound
	}
	if len(portfolio.Holdings) == 0 {
		return portfolio, []domain.MarkSuggestion{}, []domain.MarkSkip{}, nil
	}
	if s.markQuotes == nil {
		// Without a quote source nothing can be valued, and saying so per holding
		// would repeat one deployment-level fact on every row.
		return portfolio, []domain.MarkSuggestion{}, []domain.MarkSkip{}, nil
	}

	trades, err := s.trades.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return domain.Portfolio{}, nil, nil, err
	}
	basis := domain.BuildLedgerBasis(chronological(trades))
	sharesByCode := make(map[string]float64, len(basis.ByCode))
	for _, code := range basis.ByCode {
		// A code whose amortization failed has no trustworthy share count; leaving it
		// out of the map makes MarkToMarket report it as "no ledger", which is the
		// honest answer for the reader either way.
		if code.RemainingShares != nil && code.Unknown == "" {
			sharesByCode[domain.NormalizeCode(code.Code)] = *code.RemainingShares
		}
	}

	codes := make([]string, 0, len(portfolio.Holdings))
	for _, h := range portfolio.Holdings {
		codes = append(codes, h.Code)
	}
	// Failed codes come back named; MarkToMarket reports them as "no quote" from
	// their absence, so the list is not needed separately here.
	quoteByCode, _ := s.markQuotes.Quotes(ctx, userID, codes)

	suggestions, skipped := domain.MarkToMarket(portfolio.Holdings, sharesByCode, quoteByCode)
	return portfolio, suggestions, skipped, nil
}
