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
	// Missing is positions the ledger holds that the book never listed. Recording a
	// buy does not touch the holdings, so these are real positions invisible to every
	// figure in the app — the account total, the industry mix, the alerts.
	Missing []domain.MarkSuggestion `json:"missing"`
	// Changed counts the suggestions that would actually move a number, so the UI
	// can say "3 处会变" rather than making the reader diff twelve rows by eye.
	Changed int `json:"changed"`
	// Note explains an empty result, so "nothing to update" is never confused with
	// "this feature is not available here".
	Note string `json:"note,omitempty"`
	// LargeMoves counts rewrites big enough to be worth a second look — a fund split
	// changes the share count without a trade, and this cannot tell that from a book
	// nobody has updated in a year.
	LargeMoves int `json:"large_moves"`
	// CostGaps counts holdings with no recorded cost whose ledger knows one. Filling
	// them is a separate action, and saying so beats leaving those rows without a
	// 持有收益 next to newly added rows that have one.
	CostGaps int `json:"cost_gaps"`
	// DividendCaveats counts the valued positions whose ledger has a dividend in it.
	// A reinvested dividend adds no shares in this model, so those share counts may
	// be low — and the reader is about to accept a money figure derived from them.
	DividendCaveats int `json:"dividend_caveats"`
}

// MarkToMarketPreview works out what the book is worth at current prices.
//
// Read-only on purpose: this rewrites numbers the user typed in, so they see the
// before and after first. The share counts come from the trade ledger — the one
// place in the app that knows how much of something is held rather than what it was
// worth on the day someone last looked.
func (s *TradeService) MarkToMarketPreview(ctx context.Context, userID, portfolioID string) (MarkToMarketView, error) {
	portfolio, suggestions, skipped, missing, err := s.markToMarket(ctx, userID, portfolioID)
	if err != nil {
		return MarkToMarketView{}, err
	}
	view := MarkToMarketView{
		Suggestions: suggestions,
		Skipped:     skipped,
		Missing:     missing,
		AsOfNote:    domain.AsOfNote(append(append([]domain.MarkSuggestion{}, suggestions...), missing...)),
	}
	for _, suggestion := range suggestions {
		if suggestion.Material() {
			view.Changed++
		}
	}
	for _, suggestion := range append(append([]domain.MarkSuggestion{}, suggestions...), missing...) {
		if suggestion.DividendCaveat {
			view.DividendCaveats++
		}
		if suggestion.CostGap {
			view.CostGaps++
		}
		if suggestion.LargeMove {
			view.LargeMoves++
		}
	}
	switch {
	case len(portfolio.Holdings) == 0 && len(missing) == 0:
		view.Note = "这本账里还没有持仓。"
	case s.markQuotes == nil:
		view.Note = "本服务没有配置行情源，无法按行情估值。"
	case len(suggestions) == 0 && len(missing) == 0:
		view.Note = "没有一个持仓能按行情估值——需要先在交易流水里记录买入份额。"
	case view.Changed == 0 && len(missing) == 0:
		view.Note = "金额都已经是最新行情的价了，没有需要改的。"
	}
	return view, nil
}

// MarkToMarketResult is what an apply actually did.
type MarkToMarketResult struct {
	Applied int                     `json:"applied"`
	Changes []domain.MarkSuggestion `json:"changes"`
	// Added is positions taken from the ledger that the book was not listing. Counted
	// apart from Applied because adding a position is a bigger act than correcting a
	// number, and the reader agreed to both separately.
	Added    []domain.MarkSuggestion `json:"added"`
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
	portfolio, suggestions, skipped, missing, err := s.markToMarket(ctx, userID, portfolioID)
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
		Added:    []domain.MarkSuggestion{},
		Skipped:  skipped,
		AsOfNote: domain.AsOfNote(append(append([]domain.MarkSuggestion{}, suggestions...), missing...)),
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

	// Positions the ledger holds and the book was not listing. Added with their
	// ledger cost so 持有收益 is right from the first render; a position added with no
	// cost would otherwise show its whole value as profit.
	for _, suggestion := range missing {
		holding := domain.Holding{
			Code: suggestion.Code, Name: suggestion.Name, Amount: suggestion.Amount,
			CostAmount: suggestion.CostAmount,
		}
		if holding.CostAmount > 0 {
			holding.HoldingGain = domainAmountRound(holding.Amount - holding.CostAmount)
		}
		holdings = append(holdings, holding)
		result.Added = append(result.Added, suggestion)
	}

	// Nothing to write means no write: an operation that changed nothing should not
	// move the portfolio's updated_at, which is exactly the signal the dashboard
	// uses to say how fresh the amounts are.
	if result.Applied == 0 && len(result.Added) == 0 {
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
) (domain.Portfolio, []domain.MarkSuggestion, []domain.MarkSkip, []domain.MarkSuggestion, error) {
	empty := func(p domain.Portfolio) (domain.Portfolio, []domain.MarkSuggestion, []domain.MarkSkip, []domain.MarkSuggestion, error) {
		return p, []domain.MarkSuggestion{}, []domain.MarkSkip{}, []domain.MarkSuggestion{}, nil
	}
	portfolio, err := s.portfolios.Get(ctx, userID, portfolioID)
	if err != nil {
		return domain.Portfolio{}, nil, nil, nil, ErrPortfolioNotFound
	}
	if s.markQuotes == nil {
		// Without a quote source nothing can be valued, and saying so per holding
		// would repeat one deployment-level fact on every row.
		return empty(portfolio)
	}

	trades, err := s.trades.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return domain.Portfolio{}, nil, nil, nil, err
	}
	// An empty book with an empty ledger has nothing to say; an empty book with a
	// ledger has everything to say, which is why this is not an early return on the
	// holdings alone.
	basis := domain.BuildLedgerBasis(chronological(trades))
	if len(portfolio.Holdings) == 0 && len(basis.ByCode) == 0 {
		return empty(portfolio)
	}

	ledger := make(map[string]domain.LedgerPosition, len(basis.ByCode))
	for _, code := range basis.ByCode {
		// A code whose amortization failed has no trustworthy share count; leaving it
		// out of the map makes MarkToMarket report it as "no ledger", which is the
		// honest answer for the reader either way.
		if code.RemainingShares != nil && code.Unknown == "" {
			ledger[domain.NormalizeCode(code.Code)] = domain.LedgerPosition{
				Shares: *code.RemainingShares, Cost: code.RemainingCost, Name: code.Name,
				HasDividends: code.DividendAmount > 0,
			}
		}
	}

	// Both what the book lists and what the ledger holds: a position missing from the
	// holdings still needs a price before it can be reported with a value.
	codes := make([]string, 0, len(portfolio.Holdings)+len(ledger))
	seen := map[string]bool{}
	for _, h := range portfolio.Holdings {
		if code := domain.NormalizeCode(h.Code); !seen[code] {
			seen[code] = true
			codes = append(codes, h.Code)
		}
	}
	for code := range ledger {
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	// Failed codes come back named; MarkToMarket reports them as "no quote" from
	// their absence, so the list is not needed separately here.
	quoteByCode, _ := s.markQuotes.Quotes(ctx, userID, codes)

	suggestions, skipped, missing := domain.MarkToMarket(portfolio.Holdings, ledger, quoteByCode)
	return portfolio, suggestions, skipped, missing, nil
}
