package domain

import (
	"fmt"
	"sort"
	"strings"
)

// askAccountCodeCap bounds how many holding codes reach the model across the whole
// account. Ten books of fifty positions would spend real tokens on a list nobody
// reads to the end; a note says the list stops short, because a truncated list that
// looks complete is worse than a short one.
const askAccountCodeCap = 200

// AskAccountBook is one book as an account-wide question sees it.
//
// No id: the answer is prose, and a book is named by its name. Both halves of its
// P&L are here so 「哪本账赚最多」 can be answered without a second pass.
type AskAccountBook struct {
	Name     string `json:"name"`
	Archived bool   `json:"archived,omitempty"`
	// Amount is what the book holds; CashAmount is the cash beside it.
	Amount        float64  `json:"amount"`
	CashAmount    float64  `json:"cash_amount,omitempty"`
	HoldingsCount int      `json:"holdings_count"`
	Codes         []string `json:"codes,omitempty"`
	// RealizedPnL is nil for a book with no trades recorded, for the same reason the
	// portfolio cards leave it out: 「已实现 0.00」 is a claim about data that does
	// not exist.
	RealizedPnL *float64 `json:"realized_pnl,omitempty"`
	// UnrealizedPnL is nil when the book holds positions but none carries a cost.
	UnrealizedPnL *float64 `json:"unrealized_pnl,omitempty"`
	TradeCount    int      `json:"trade_count"`
	FeeTotal      float64  `json:"fee_total,omitempty"`
}

// AskAccountContext is the whole account as one question may be answered from.
//
// It exists because the drawer is global while AskContext is per book: 「我一共交了
// 多少手续费」 and 「哪本账赚最多」 had no context to be answered from at all, so the
// assistant said so rather than answering.
//
// The scope split is deliberate and is the same one the dashboard draws:
// 「现在持有」 excludes archived books, 「一共赚了」 includes what they banked. Two
// figures that look like they should agree and do not are the failure mode here, so
// Notes says the split out loud.
type AskAccountContext struct {
	Books []AskAccountBook `json:"books"`

	LiveBookCount     int `json:"live_book_count"`
	ArchivedBookCount int `json:"archived_book_count,omitempty"`
	// HeldAmount, CashAmount and HoldingsCount are 「现在持有」: live books only.
	HeldAmount    float64 `json:"held_amount"`
	CashAmount    float64 `json:"cash_amount,omitempty"`
	HoldingsCount int     `json:"holdings_count"`

	// RealizedPnL is 「一共落袋」 across every book including archived ones, nil when
	// the account has no ledger at all.
	RealizedPnL          *float64 `json:"realized_pnl,omitempty"`
	RealizedSkippedCodes []string `json:"realized_skipped_codes,omitempty"`
	// UnrealizedPnL is the paper gain on what the account holds now, nil when it
	// holds positions but none of them carries a cost.
	UnrealizedPnL *float64 `json:"unrealized_pnl,omitempty"`
	// TotalPnL is nil whenever either half is: the sum of a number and an unknown
	// is not a number.
	TotalPnL       *float64 `json:"total_pnl,omitempty"`
	UncostedCodes  []string `json:"uncosted_codes,omitempty"`
	UncostedAmount float64  `json:"uncosted_amount,omitempty"`
	// FeeTotal is every fee in the ledger, nil without a ledger. It is already
	// inside RealizedPnL rather than a further deduction — Notes says so, because a
	// model handed both would otherwise subtract it twice.
	FeeTotal   *float64 `json:"fee_total,omitempty"`
	TradeCount int      `json:"trade_count"`

	// Notes are the caveats that apply to the figures above. They ride inside the
	// context so the model quotes them instead of presenting a gap as a zero.
	Notes []string `json:"notes,omitempty"`
}

// AskAccountInput is everything the account snapshot is built from.
//
// LedgerError exists because 「没有流水」 and 「流水没读出来」 lead to opposite
// answers: the first tells the user to go record their trades, the second tells them
// this figure is missing. The dashboard shipped that conflation once already.
type AskAccountInput struct {
	Books       []Portfolio
	Trades      []Trade
	LedgerError string
}

// BuildAskAccountContext assembles the account-wide snapshot.
//
// Every figure comes from the functions the rest of the app already uses —
// BuildLedgerBasis per book, then BuildBookPnL over live holdings — rather than a
// second copy of those rules here. Amortization stays per book: pooling by code
// across books would net a buy in one against a sale in another, and the account
// total would then contradict the ledger tab meant to explain it.
func BuildAskAccountContext(in AskAccountInput) AskAccountContext {
	books, trades := in.Books, in.Trades
	// A read that failed produces no ledger figures at all. Treating the empty slice
	// as the ledger would publish a 0 nobody computed.
	if in.LedgerError != "" {
		trades = nil
	}
	out := AskAccountContext{Books: []AskAccountBook{}, TradeCount: len(trades)}

	byBook := map[string][]Trade{}
	order := []string{}
	seen := map[string]bool{}
	for _, book := range books {
		order = append(order, book.ID)
		seen[book.ID] = true
	}
	ledgerOnly := 0
	for _, trade := range trades {
		if !seen[trade.PortfolioID] {
			order = append(order, trade.PortfolioID)
			seen[trade.PortfolioID] = true
			ledgerOnly++
		}
		byBook[trade.PortfolioID] = append(byBook[trade.PortfolioID], trade)
	}

	realized := 0.0
	fees := 0.0
	skipped := map[string]bool{}
	for _, id := range order {
		basis := BuildLedgerBasis(byBook[id])
		realized += basis.RealizedPnL
		fees += basis.FeeTotal
		for _, code := range basis.SkippedCodes {
			skipped[code] = true
		}
	}

	var liveHoldings []Holding
	codes := 0
	truncated := false
	for _, book := range books {
		basis := BuildLedgerBasis(byBook[book.ID])
		pnl := BuildBookPnL(book.Holdings, basis)
		entry := AskAccountBook{
			Name:          book.Name,
			Archived:      book.Archived(),
			Amount:        round2(sumHoldingAmount(book.Holdings)),
			CashAmount:    round2(book.CashAmount),
			HoldingsCount: len(book.Holdings),
			UnrealizedPnL: pnl.Unrealized,
			TradeCount:    len(byBook[book.ID]),
			FeeTotal:      round2(basis.FeeTotal),
		}
		if len(byBook[book.ID]) > 0 {
			banked := pnl.Realized
			entry.RealizedPnL = &banked
		}
		for _, holding := range book.Holdings {
			if codes >= askAccountCodeCap {
				truncated = true
				break
			}
			if code := NormalizeCode(holding.Code); code != "" {
				entry.Codes = append(entry.Codes, code)
				codes++
			}
		}
		out.Books = append(out.Books, entry)

		// An archived book is retired: what it used to hold is not what the account
		// holds now. Its banked half is counted above regardless.
		if book.Archived() {
			out.ArchivedBookCount++
			continue
		}
		out.LiveBookCount++
		out.HeldAmount += entry.Amount
		out.CashAmount += book.CashAmount
		out.HoldingsCount += len(book.Holdings)
		liveHoldings = append(liveHoldings, book.Holdings...)
	}
	out.HeldAmount = round2(out.HeldAmount)
	out.CashAmount = round2(out.CashAmount)

	combined := BuildBookPnL(liveHoldings, LedgerBasis{RealizedPnL: realized})
	out.UnrealizedPnL = combined.Unrealized
	out.UncostedCodes = combined.UncostedCodes
	out.UncostedAmount = combined.UncostedAmount
	// No ledger means no banked figure, and therefore no total.
	if len(trades) > 0 {
		banked := combined.Realized
		out.RealizedPnL = &banked
		out.TotalPnL = combined.Total
		fee := round2(fees)
		out.FeeTotal = &fee
	}
	for code := range skipped {
		out.RealizedSkippedCodes = append(out.RealizedSkippedCodes, code)
	}
	sort.Strings(out.RealizedSkippedCodes)

	out.Notes = askAccountNotes(out, askAccountNoteFacts{
		ledgerOnly:  ledgerOnly,
		truncated:   truncated,
		ledgerError: in.LedgerError,
	})
	return out
}

// askAccountNoteFacts are the things only the builder knows, which the figures
// themselves do not carry.
type askAccountNoteFacts struct {
	ledgerOnly  int
	truncated   bool
	ledgerError string
}

// askAccountNotes spells out every gap in the figures above.
//
// Written as prose the model can quote verbatim: the failure this guards against is
// an answer that reads as complete while missing a book, a cost basis or a sale.
func askAccountNotes(ctx AskAccountContext, facts askAccountNoteFacts) []string {
	notes := []string{}
	if facts.ledgerError != "" {
		notes = append(notes, "交易流水这次没读出来（"+facts.ledgerError+
			"），所以落袋盈亏、总盈亏、手续费这次都给不出——这不代表它们是 0，也不代表没有流水")
	}
	if ctx.ArchivedBookCount > 0 {
		notes = append(notes, fmt.Sprintf(
			"账户里有 %d 本已归档组合。「现在持有」的金额、持仓数、现金都不含它们；"+
				"「一共落袋」含它们已经赚到的部分——这两个口径本来就不同，不要当成矛盾",
			ctx.ArchivedBookCount))
	}
	if facts.ledgerOnly > 0 {
		notes = append(notes, fmt.Sprintf(
			"有 %d 本组合只剩流水、组合本身已删除，它们落袋的部分已计入总数，但不出现在持仓里", facts.ledgerOnly))
	}
	if ctx.FeeTotal != nil && *ctx.FeeTotal > 0 {
		notes = append(notes, "手续费合计已包含在落袋盈亏里（买入的费用抬高成本、卖出的费用压低回款），不是另外再扣一笔")
	}
	if ctx.RealizedPnL == nil && facts.ledgerError == "" {
		notes = append(notes, "账户里没有任何交易流水，所以落袋盈亏是未知，不是 0；总盈亏也因此给不出")
	}
	if ctx.UnrealizedPnL == nil {
		notes = append(notes, "当前持有仓位，但没有任何一行填了成本，所以浮盈是未知，不是 0")
	}
	// Sized in money, always. A list of codes on its own cannot tell the reader
	// whether the gap matters.
	if len(ctx.UncostedCodes) > 0 {
		notes = append(notes, fmt.Sprintf(
			"有 %d 个持仓没记成本、合计 %.2f 元，浮盈算不到它们：%s",
			len(ctx.UncostedCodes), ctx.UncostedAmount, strings.Join(ctx.UncostedCodes, "、")))
	}
	if len(ctx.RealizedSkippedCodes) > 0 {
		notes = append(notes, fmt.Sprintf(
			"以下代码卖出时没记份额，落袋盈亏算不出、没有计入总数：%s",
			strings.Join(ctx.RealizedSkippedCodes, "、")))
	}
	if facts.truncated {
		notes = append(notes, fmt.Sprintf("代码清单最多只列 %d 个，这里没列完，别把它当成持仓的全部", askAccountCodeCap))
	}
	return notes
}

func sumHoldingAmount(holdings []Holding) float64 {
	total := 0.0
	for _, holding := range holdings {
		total += holding.Amount
	}
	return total
}
