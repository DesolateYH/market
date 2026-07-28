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
