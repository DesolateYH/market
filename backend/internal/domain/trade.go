package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidTrade marks a ledger row the caller got wrong, so the HTTP layer can
// answer 400 with the Chinese reason instead of falling through to a 500.
var ErrInvalidTrade = errors.New("交易流水无效")

// MaxPortfolioTrades bounds one portfolio's ledger. Everything downstream (cost
// basis, realized P&L, the ledger tab) loads the whole history at once, so an
// unbounded table would eventually make those pages unopenable rather than slow.
const MaxPortfolioTrades = 5000

// tradeDateLayout is the exchange calendar day. Time of day is deliberately not
// recorded: none of the derived numbers are intraday, and asking for it would
// invite guesses.
const tradeDateLayout = "2006-01-02"

// earliestTradeYear rejects dates that cannot be a real trade for this app's
// markets while still catching the common typo of a wrong leading digit.
const earliestTradeYear = 1990

type TradeSide string

const (
	TradeSideBuy      TradeSide = "buy"
	TradeSideSell     TradeSide = "sell"
	TradeSideDividend TradeSide = "dividend"
)

func (s TradeSide) Valid() bool {
	switch s {
	case TradeSideBuy, TradeSideSell, TradeSideDividend:
		return true
	}
	return false
}

// Label is the Chinese wording used in the UI, reports and notifications. An
// unknown side renders as itself rather than as an empty string, so a row that
// somehow got a bad value is visible instead of blank.
func (s TradeSide) Label() string {
	switch s {
	case TradeSideBuy:
		return "买入"
	case TradeSideSell:
		return "卖出"
	case TradeSideDividend:
		return "分红"
	}
	return string(s)
}

// Trade is one line of a portfolio's ledger.
//
// Amount is the cash that moved, never signed — the side carries the direction.
// Shares is optional because the app's holdings are amount-based: a user who
// only remembers "投了 1000 块" can still record the trade, and the cost basis
// derived from a buy-only history is exact without shares. Shares only become
// required once something is sold, because amortizing cost across a partial sale
// is impossible without them (see TradeBasis).
type Trade struct {
	ID          string    `json:"id"`
	PortfolioID string    `json:"portfolio_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name,omitempty"`
	Side        TradeSide `json:"side"`
	TradeDate   string    `json:"trade_date"`
	Amount      float64   `json:"amount"`
	Shares      *float64  `json:"shares,omitempty"`
	Fee         float64   `json:"fee,omitempty"`
	Note        string    `json:"note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Price is the implied unit price. It is derived rather than stored so that it
// can never disagree with amount and shares.
func (t Trade) Price() (float64, bool) {
	if t.Shares == nil || *t.Shares <= 0 {
		return 0, false
	}
	return t.Amount / *t.Shares, true
}

// NormalizeTrade validates and canonicalizes one row. now is the wall clock; the
// trade date is compared against the exchange day derived from it, not the
// server's day, so a container in UTC still accepts a trade dated "today".
func NormalizeTrade(trade Trade, now time.Time) (Trade, error) {
	trade.Code = NormalizeCode(trade.Code)
	if trade.Code == "" {
		return Trade{}, fmt.Errorf("%w：请填写代码", ErrInvalidTrade)
	}
	if len([]rune(trade.Code)) > MaxCodeRunes {
		return Trade{}, fmt.Errorf("%w：代码不能超过 %d 个字符", ErrInvalidTrade, MaxCodeRunes)
	}
	trade.Name = strings.TrimSpace(trade.Name)
	if err := validateNameLength(trade.Name, "名称", ErrInvalidTrade); err != nil {
		return Trade{}, err
	}
	if !trade.Side.Valid() {
		return Trade{}, fmt.Errorf("%w：交易类型只能是买入、卖出或分红", ErrInvalidTrade)
	}
	normalizedDate, err := normalizeTradeDate(trade.TradeDate, now)
	if err != nil {
		return Trade{}, err
	}
	trade.TradeDate = normalizedDate

	if trade.Amount <= 0 {
		return Trade{}, fmt.Errorf("%w：金额必须大于 0（方向由交易类型决定）", ErrInvalidTrade)
	}
	if !withinMoneyRange(trade.Amount) {
		return Trade{}, fmt.Errorf("%w：金额超出可处理范围（上限 %.0f）", ErrInvalidTrade, MaxMoneyAmount)
	}
	if trade.Fee < 0 {
		return Trade{}, fmt.Errorf("%w：费用不能为负", ErrInvalidTrade)
	}
	if !withinMoneyRange(trade.Fee) {
		return Trade{}, fmt.Errorf("%w：费用超出可处理范围（上限 %.0f）", ErrInvalidTrade, MaxMoneyAmount)
	}
	if trade.Shares != nil {
		if trade.Side == TradeSideDividend {
			// Pointing the way matters: a reinvested dividend recorded as a cash one
			// understates the share count, which now flows into the amount that
			// mark-to-market writes onto the holding.
			return Trade{}, fmt.Errorf("%w：分红按现金到账记账，不需要填份额；红利再投请改记为「买入」（金额填分红额，份额填再投得到的份额）", ErrInvalidTrade)
		}
		if *trade.Shares <= 0 || !withinMoneyRange(*trade.Shares) {
			return Trade{}, fmt.Errorf("%w：份额必须大于 0", ErrInvalidTrade)
		}
	}
	trade.Note = strings.TrimSpace(trade.Note)
	if tooLong(trade.Note, MaxDescriptionRunes) {
		return Trade{}, fmt.Errorf("%w：备注不能超过 %d 个字符", ErrInvalidTrade, MaxDescriptionRunes)
	}
	return trade, nil
}

func normalizeTradeDate(value string, now time.Time) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%w：请填写交易日期", ErrInvalidTrade)
	}
	// ParseInLocation with a strict layout rejects 2026/07/01 and 2026-02-31 both;
	// time.Parse would happily roll February 31st over into March.
	parsed, err := time.ParseInLocation(tradeDateLayout, trimmed, marketZone())
	if err != nil {
		return "", fmt.Errorf("%w：交易日期格式应为 2006-01-02", ErrInvalidTrade)
	}
	if parsed.Year() < earliestTradeYear {
		return "", fmt.Errorf("%w：交易日期不能早于 %d 年", ErrInvalidTrade, earliestTradeYear)
	}
	today := now.In(marketZone()).Format(tradeDateLayout)
	if parsed.Format(tradeDateLayout) > today {
		return "", fmt.Errorf("%w：交易日期不能晚于今天（%s）", ErrInvalidTrade, today)
	}
	return parsed.Format(tradeDateLayout), nil
}

// TradeIdentity is what makes two rows "the same trade".
//
// One definition, because two places need to agree on it: the CSV importer warns
// about rows the ledger already has, and the assistant warns about a proposal that
// matches one. Two copies of this rule would drift, and the drift would show up as
// a warning on one path and silence on the other for the same pair of rows.
//
// The note is deliberately out: re-exporting and re-importing must still match, and
// a user who retyped a note has not made it a different trade. Shares are formatted
// rather than compared as floats so a nil count and a 0 count stay distinguishable.
func TradeIdentity(t Trade) string {
	shares := "-"
	if t.Shares != nil {
		shares = fmt.Sprintf("%.6f", *t.Shares)
	}
	return fmt.Sprintf("%s|%s|%s|%.4f|%s|%.4f", t.TradeDate, t.Side, t.Code, t.Amount, shares, t.Fee)
}
