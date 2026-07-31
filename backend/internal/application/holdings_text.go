package application

import (
	"fmt"
	"strconv"
	"strings"

	"market-backend/internal/domain"
)

// ParseHoldingsText reads pasted "name amount" lines. Two columns do not need
// a language model, and routing them through one would only add a way to be
// wrong. Unparsable lines are reported with their line number rather than
// dropped.
func ParseHoldingsText(text string) ([]domain.ImportedHoldingDraft, []string) {
	drafts := []domain.ImportedHoldingDraft{}
	problems := []string{}
	for i, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.ReplaceAll(rawLine, "\r", ""))
		if line == "" {
			continue
		}
		name, amount, err := parseHoldingLine(line)
		if err != nil {
			problems = append(problems, fmt.Sprintf("第 %d 行无法解析（%s）：%v", i+1, line, err))
			continue
		}
		drafts = append(drafts, domain.ImportedHoldingDraft{Name: name, Amount: amount, RawText: line})
	}
	return drafts, problems
}

func parseHoldingLine(line string) (string, float64, error) {
	// The currency sign is stripped before splitting so a thousands separator
	// cannot leave it stranded on a fragment ("¥12" "345.67"), which would
	// make that fragment look like part of the name. "元" is deliberately not
	// stripped here: it is a common substring of fund names ("多元", "元宇宙"),
	// so it is only removed from the amount itself.
	normalized := strings.NewReplacer("\t", " ", ",", " ", "，", " ", "¥", "", "￥", "").Replace(line)
	fields := strings.Fields(normalized)
	if len(fields) < 2 {
		return "", 0, fmt.Errorf("需要“名称 金额”两列")
	}

	// A thousands separator turns one number into several fields; glue the
	// trailing numeric fields back together before parsing.
	amountStart := len(fields) - 1
	for amountStart > 1 && isAmountFragment(fields[amountStart-1]) {
		amountStart--
	}
	amountText := strings.Join(fields[amountStart:], "")
	amount, err := parseAmountText(amountText)
	if err != nil {
		return "", 0, err
	}

	name := strings.TrimSpace(strings.Join(fields[:amountStart], " "))
	if name == "" {
		return "", 0, fmt.Errorf("缺少名称")
	}
	return name, amount, nil
}

func isAmountFragment(field string) bool {
	if field == "" {
		return false
	}
	for _, r := range field {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func parseAmountText(value string) (float64, error) {
	cleaned := strings.NewReplacer("¥", "", "￥", "", "元", "", " ", "").Replace(value)
	if cleaned == "" {
		return 0, fmt.Errorf("缺少金额")
	}
	amount, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, fmt.Errorf("金额 %q 不是数字", value)
	}
	if amount <= 0 {
		return 0, fmt.Errorf("金额必须大于 0")
	}
	return amount, nil
}
