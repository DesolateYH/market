package application

import (
	"context"
	"log"
	"math"
	"sort"
	"time"

	"market-backend/internal/domain"
)

// maxAssetVerdicts bounds the judgement timeline on the detail page.
const maxAssetVerdicts = 20

// maxAssetTradeRows bounds the ledger rows shown for the code. A ten-year history
// would push every section below it off the page, and the roll-up above already
// answers "how much"; these rows answer "when".
const maxAssetTradeRows = 20

// AssetPortfolios lists the account's portfolios with their holdings.
type AssetPortfolios interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

// AssetHolding is one portfolio's position in the asset.
type AssetHolding struct {
	PortfolioID   string  `json:"portfolio_id"`
	PortfolioName string  `json:"portfolio_name"`
	Amount        float64 `json:"amount"`
	// WeightPct is the position's share of that portfolio, 0-100. The same
	// ¥10,000 is a rounding error in one book and a concentrated bet in another.
	WeightPct float64 `json:"weight_pct"`
}

// AssetDetail is everything the app knows about one code, gathered in one place.
//
// It exists because the information was already there and unreachable: the net
// value was on the analysis page, the position in the portfolio table, the
// judgements in a run detail, and the news in a feed — four pages to answer
// "what do I know about this fund".
type AssetDetail struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Industry is the board a listed share trades under. Empty for a fund, an
	// index ETF or an offshore name — none of those have one, which is a fact
	// rather than a lookup that failed.
	Industry   string             `json:"industry,omitempty"`
	Quote      *domain.AssetQuote `json:"quote,omitempty"`
	QuoteError string             `json:"quote_error,omitempty"`
	// HeldIn is empty for a code that is only watched, not held. That is a real
	// state, not a missing one.
	HeldIn      []AssetHolding `json:"held_in"`
	TotalAmount float64        `json:"total_amount"`
	// ArchivedAmount is how much of this code sits in archived books, which are
	// left out of HeldIn and TotalAmount. Named rather than merely dropped:
	// someone who remembers holding more of this is owed an account of where the
	// rest went, and the ledger below still shows the trades that put it there.
	ArchivedAmount float64               `json:"archived_amount,omitempty"`
	ArchivedBooks  int                   `json:"archived_books,omitempty"`
	Disclosure     *domain.FundPortfolio `json:"disclosure,omitempty"`
	// Ledger is nil for a code that was never traded, and for a ledger read that
	// failed. Zeroes would say "you banked nothing on this", which is a claim
	// about data that does not exist.
	Ledger   *AssetLedger     `json:"ledger,omitempty"`
	Verdicts []domain.Verdict `json:"verdicts"`
	// VerdictScore is how this analysis has done on this code specifically. nil
	// when no scorer is wired or the settlement could not be run at all — never a
	// zeroed struct, which would read as "judged and never right".
	VerdictScore *VerdictCodeScore `json:"verdict_score,omitempty"`
	News         []domain.NewsItem `json:"news"`
}

// AssetLedgerBook is what one portfolio's ledger says about this code.
type AssetLedgerBook struct {
	PortfolioID   string `json:"portfolio_id"`
	PortfolioName string `json:"portfolio_name"`
	TradeCount    int    `json:"trade_count"`
	// RealizedPnL is nil when this book's cost could not be amortized, with
	// Unknown carrying the reason. Never 0 in that case.
	RealizedPnL    *float64 `json:"realized_pnl,omitempty"`
	Unknown        string   `json:"unknown,omitempty"`
	BuyAmount      float64  `json:"buy_amount"`
	SellAmount     float64  `json:"sell_amount"`
	DividendAmount float64  `json:"dividend_amount"`
	RemainingCost  *float64 `json:"remaining_cost,omitempty"`
	FirstDate      string   `json:"first_date,omitempty"`
	LastDate       string   `json:"last_date,omitempty"`
}

// AssetLedgerTrade is one ledger row for this code, labelled with its book.
type AssetLedgerTrade struct {
	PortfolioID   string           `json:"portfolio_id"`
	PortfolioName string           `json:"portfolio_name"`
	Side          domain.TradeSide `json:"side"`
	TradeDate     string           `json:"trade_date"`
	Amount        float64          `json:"amount"`
	// Shares is nil when it was not recorded — the same distinction the ledger
	// tab keeps, because a 0 there would drive a cost amortization.
	Shares *float64 `json:"shares,omitempty"`
	Fee    float64  `json:"fee,omitempty"`
	Note   string   `json:"note,omitempty"`
}

// AssetLedger is what the account did with one code, rolled up across books.
//
// It exists because "did I make money on this fund" was answerable only one
// portfolio at a time, in a tab, while every other fact about the code is
// gathered on this page.
type AssetLedger struct {
	TradeCount     int     `json:"trade_count"`
	BuyAmount      float64 `json:"buy_amount"`
	SellAmount     float64 `json:"sell_amount"`
	DividendAmount float64 `json:"dividend_amount"`
	FeeAmount      float64 `json:"fee_amount"`
	// RealizedPnL sums only the books that could be amortized; UnamortizedBooks
	// names the rest. A total that silently drops them reads as complete.
	RealizedPnL      float64  `json:"realized_pnl"`
	UnamortizedBooks []string `json:"unamortized_books,omitempty"`
	// Books is one line per portfolio that has trades for this code, in the
	// order the account's portfolio list gives them.
	Books []AssetLedgerBook `json:"books"`
	// Trades are the most recent rows, newest first, capped at maxAssetTradeRows.
	// TradeCount above is over the whole history, so the two disagree on purpose
	// once the cap bites — the card says so.
	Trades    []AssetLedgerTrade `json:"trades"`
	FirstDate string             `json:"first_date,omitempty"`
	LastDate  string             `json:"last_date,omitempty"`
}

type AssetDetailServiceArgs struct {
	Portfolios AssetPortfolios
	Quotes     MarketDataProvider
	Fund       FundPortfolioFetcher
	Verdicts   AskVerdicts
	News       AssetNews
	Industries StockIndustryClassifier
	Trades     AssetTrades
	// Scorer is optional: without it the page shows the judgements without saying
	// how they turned out, exactly as it did before.
	Scorer AssetVerdictScorer
}

// AssetVerdictScorer settles this code's judgements (application.VerdictService).
type AssetVerdictScorer interface {
	ScoreByCode(ctx context.Context, userID, code string) (VerdictCodeScore, error)
}

// AssetTrades yields the whole account's ledger, oldest first. The service needs
// every book's rows because amortization is per book.
type AssetTrades interface {
	ListByUser(ctx context.Context, userID string) ([]domain.Trade, error)
}

// AssetNews yields recent headlines mentioning a name.
type AssetNews interface {
	List(ctx context.Context, source, category, keyword string, limit int) ([]domain.NewsItem, error)
}

type AssetDetailService struct {
	portfolios AssetPortfolios
	quotes     MarketDataProvider
	fund       FundPortfolioFetcher
	verdicts   AskVerdicts
	news       AssetNews
	industries StockIndustryClassifier
	trades     AssetTrades
	scorer     AssetVerdictScorer
}

func NewAssetDetailService(args AssetDetailServiceArgs) *AssetDetailService {
	return &AssetDetailService{
		portfolios: args.Portfolios,
		quotes:     args.Quotes,
		fund:       args.Fund,
		verdicts:   args.Verdicts,
		news:       args.News,
		industries: args.Industries,
		trades:     args.Trades,
		scorer:     args.Scorer,
	}
}

// Detail gathers what is known about one code.
//
// Every source is best-effort and independent: a fund with no disclosure still
// shows its positions, and a code with no quote still shows its judgement
// history. One upstream being down must not blank the page.
func (s *AssetDetailService) Detail(ctx context.Context, userID, code string) (AssetDetail, error) {
	normalized := domain.NormalizeCode(code)
	detail := AssetDetail{
		Code:     normalized,
		HeldIn:   []AssetHolding{},
		Verdicts: []domain.Verdict{},
		News:     []domain.NewsItem{},
	}

	if s.quotes != nil {
		quote, err := s.quotes.Quote(ctx, normalized, "")
		if err != nil {
			detail.QuoteError = err.Error()
		} else {
			detail.Quote = &quote
			detail.Name = quote.Name
		}
	}

	// bookNames labels the ledger lines below. A book deleted after its trades
	// were recorded is absent here, and the id stands in for its name.
	bookNames := map[string]string{}
	if s.portfolios != nil {
		portfolios, err := s.portfolios.List(ctx, userID)
		if err == nil {
			for _, portfolio := range portfolios {
				// Named for the ledger lines whatever its state: an archived book's
				// trades are still in the history below, and labelling them with a
				// raw id would make the ledger unreadable for exactly the books whose
				// history is the reason to keep them.
				bookNames[portfolio.ID] = portfolio.Name
				total := 0.0
				for _, holding := range portfolio.Holdings {
					total += holding.Amount
				}
				for _, holding := range portfolio.Holdings {
					if domain.NormalizeCode(holding.Code) != normalized {
						continue
					}
					// 合计持有 means the same here as on the dashboard: what is held
					// now. A retired book's position is reported separately rather
					// than folded in or silently dropped.
					if portfolio.Archived() {
						detail.ArchivedAmount += holding.Amount
						detail.ArchivedBooks++
						if detail.Name == "" {
							detail.Name = holding.Name
						}
						continue
					}
					entry := AssetHolding{
						PortfolioID:   portfolio.ID,
						PortfolioName: portfolio.Name,
						Amount:        holding.Amount,
					}
					if total > 0 {
						entry.WeightPct = holding.Amount / total * 100
					}
					detail.HeldIn = append(detail.HeldIn, entry)
					detail.TotalAmount += holding.Amount
					if detail.Name == "" {
						detail.Name = holding.Name
					}
				}
			}
		}
	}

	if s.fund != nil {
		disclosures, _ := s.fund.FundPortfolios(ctx, []string{normalized}, 15*time.Second)
		if disclosure, ok := disclosures[normalized]; ok {
			detail.Disclosure = &disclosure
		}
	}

	// Best-effort like everything else here: a code with no industry board (a
	// fund, an index ETF, an offshore name) simply has no industry to show.
	//
	// The name check is the six-digit collision guard: 000001 is 华夏成长混合 to
	// the fund API and 平安银行 to the exchange. 「所属行业 银行Ⅱ」 printed under
	// the title 华夏成长混合 is worse than nothing.
	//
	// It needs a name of our own to check against, and there is not always one:
	// with the quote source down and the code held nowhere, NamesAgree has
	// nothing to contradict and agrees with anything. The board listing is not
	// itself evidence — a fund code colliding with a listed stock is the whole
	// reason this guard exists — so with nothing to compare, the honest answer
	// is no industry and no name. The failed quote is already reported, and the
	// name drives the news search further down, so adopting it would also fill
	// the page with headlines about the other instrument.
	if s.industries != nil && detail.Name != "" {
		industries, _ := s.industries.StockIndustries(ctx, []string{normalized}, 10*time.Second)
		if industry, ok := industries[normalized]; ok && domain.NamesAgree(detail.Name, industry.Name) {
			detail.Industry = industry.Industry
		}
	}

	if s.trades != nil {
		trades, err := s.trades.ListByUser(ctx, userID)
		if err == nil {
			detail.Ledger = buildAssetLedger(normalized, trades, bookNames)
		}
	}

	if s.verdicts != nil {
		verdicts, err := s.verdicts.ListByCode(ctx, userID, normalized, maxAssetVerdicts)
		if err == nil {
			detail.Verdicts = verdicts
		}
	}

	// Only worth settling if there is something to settle. A failure leaves the
	// judgements on the page unlabelled rather than taking the page down: the score
	// is context, the analysis itself is the content.
	if s.scorer != nil && len(detail.Verdicts) > 0 {
		if score, err := s.scorer.ScoreByCode(ctx, userID, normalized); err == nil {
			detail.VerdictScore = &score
		} else {
			log.Printf("asset detail: verdict score for %s: %v", normalized, err)
		}
	}

	// Search by display name, not by code: Chinese financial feeds write 易方达消费
	// rather than 110022, so a code search returns nothing for every fund.
	if s.news != nil && len([]rune(detail.Name)) >= 2 {
		items, err := s.news.List(ctx, "", "", detail.Name, 10)
		if err == nil {
			detail.News = items
		}
	}

	if detail.Name == "" {
		detail.Name = normalized
	}
	return detail, nil
}

// buildAssetLedger rolls one code's trades up across the account.
//
// Each book is amortized against its own rows only, then the computable ones are
// summed. Pooling by code across books would net a buy in one against a sale in
// another, and this page would contradict the ledger tab meant to explain it —
// the same invariant the portfolio cards and the dashboard total are built on.
//
// Returns nil when the code was never traded: an all-zero block would answer
// "what did I bank on this" with a number instead of "you never traded it".
func buildAssetLedger(code string, trades []domain.Trade, bookNames map[string]string) *AssetLedger {
	byBook := map[string][]domain.Trade{}
	order := []string{}
	for _, trade := range trades {
		if domain.NormalizeCode(trade.Code) != code {
			continue
		}
		if _, seen := byBook[trade.PortfolioID]; !seen {
			order = append(order, trade.PortfolioID)
		}
		byBook[trade.PortfolioID] = append(byBook[trade.PortfolioID], trade)
	}
	if len(order) == 0 {
		return nil
	}

	ledger := &AssetLedger{
		Books:  make([]AssetLedgerBook, 0, len(order)),
		Trades: []AssetLedgerTrade{},
	}
	for _, portfolioID := range order {
		rows := byBook[portfolioID]
		// One code's amortization never depends on another's, so the basis of the
		// filtered rows equals the basis this code has in the full book.
		basis := domain.BuildLedgerBasis(rows)
		if len(basis.ByCode) == 0 {
			continue
		}
		perCode := basis.ByCode[0]
		name := bookNames[portfolioID]
		if name == "" {
			name = portfolioID
		}
		book := AssetLedgerBook{
			PortfolioID:    portfolioID,
			PortfolioName:  name,
			TradeCount:     perCode.TradeCount,
			RealizedPnL:    perCode.RealizedPnL,
			Unknown:        perCode.Unknown,
			BuyAmount:      perCode.BuyAmount,
			SellAmount:     perCode.SellAmount,
			DividendAmount: perCode.DividendAmount,
			RemainingCost:  perCode.RemainingCost,
			FirstDate:      perCode.FirstDate,
			LastDate:       perCode.LastDate,
		}
		ledger.Books = append(ledger.Books, book)

		ledger.TradeCount += book.TradeCount
		ledger.BuyAmount += book.BuyAmount
		ledger.SellAmount += book.SellAmount
		ledger.DividendAmount += book.DividendAmount
		ledger.FeeAmount += perCode.FeeAmount
		if book.RealizedPnL != nil {
			ledger.RealizedPnL += *book.RealizedPnL
		} else {
			ledger.UnamortizedBooks = append(ledger.UnamortizedBooks, name)
		}
		if ledger.FirstDate == "" || (book.FirstDate != "" && book.FirstDate < ledger.FirstDate) {
			ledger.FirstDate = book.FirstDate
		}
		if book.LastDate > ledger.LastDate {
			ledger.LastDate = book.LastDate
		}
	}
	if len(ledger.Books) == 0 {
		return nil
	}

	// Newest first across every book: "what happened recently" does not care which
	// account it happened in, and the row says which anyway.
	rows := make([]domain.Trade, 0, ledger.TradeCount)
	for _, portfolioID := range order {
		rows = append(rows, byBook[portfolioID]...)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].TradeDate != rows[j].TradeDate {
			return rows[i].TradeDate > rows[j].TradeDate
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	if len(rows) > maxAssetTradeRows {
		rows = rows[:maxAssetTradeRows]
	}
	for _, trade := range rows {
		name := bookNames[trade.PortfolioID]
		if name == "" {
			name = trade.PortfolioID
		}
		ledger.Trades = append(ledger.Trades, AssetLedgerTrade{
			PortfolioID: trade.PortfolioID, PortfolioName: name, Side: trade.Side,
			TradeDate: trade.TradeDate, Amount: trade.Amount, Shares: trade.Shares,
			Fee: trade.Fee, Note: trade.Note,
		})
	}
	ledger.BuyAmount = math.Round(ledger.BuyAmount*100) / 100
	ledger.SellAmount = math.Round(ledger.SellAmount*100) / 100
	ledger.DividendAmount = math.Round(ledger.DividendAmount*100) / 100
	ledger.FeeAmount = math.Round(ledger.FeeAmount*100) / 100
	ledger.RealizedPnL = math.Round(ledger.RealizedPnL*100) / 100
	sort.Strings(ledger.UnamortizedBooks)
	return ledger
}
