package domain

import (
	"fmt"
	"strings"
)

// Upper bounds on free-text input. Nothing legitimate comes close; without
// them a 10k-character portfolio name is accepted and then has to be rendered
// in every list, report and notification title that mentions it.
const (
	MaxNameRunes        = 100
	MaxDescriptionRunes = 1000
	MaxCodeRunes        = 32
)

// MaxMoneyAmount bounds every money field. Being finite is not enough: 1e308 is
// a finite float64, but two of them sum to +Inf, and +Inf cannot be encoded as
// JSON — so a single oversized holding made the portfolio list and the dashboard
// answer 200 with an empty body for the whole account, silently, until the row
// was deleted.
//
// Ten trillion is past any real position and still leaves room to sum a hundred
// thousand of them without overflowing (see
// TestMaxMoneyAmountLeavesHeadroomForAggregation).
const MaxMoneyAmount = 1e13

// withinMoneyRange reports whether v is a finite amount small enough to be
// summed and serialized.
func withinMoneyRange(v float64) bool {
	return isFiniteAmount(v) && v <= MaxMoneyAmount && v >= -MaxMoneyAmount
}

// ValidateCashAmount bounds a portfolio's cash the same way, since it lands in
// the same totals.
func ValidateCashAmount(v float64) error {
	if v < 0 {
		return fmt.Errorf("%w：可用现金不能为负", ErrInvalidPortfolio)
	}
	if !withinMoneyRange(v) {
		return fmt.Errorf("%w：可用现金超出可处理范围（上限 %.0f）", ErrInvalidPortfolio, MaxMoneyAmount)
	}
	return nil
}

// tooLong reports whether s exceeds max runes (not bytes — a CN name is 3
// bytes per character and would otherwise get a third of the allowance).
func tooLong(s string, max int) bool {
	return len([]rune(strings.TrimSpace(s))) > max
}

func validateNameLength(name, label string, wrapped error) error {
	if tooLong(name, MaxNameRunes) {
		return fmt.Errorf("%w：%s不能超过 %d 个字符", wrapped, label, MaxNameRunes)
	}
	return nil
}
