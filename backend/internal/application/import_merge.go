package application

import (
	"fmt"
	"strconv"
	"strings"

	"market-backend/internal/domain"
)

// mergeImportDrafts folds the per-slice readings into one list. Overlapping
// slices are guaranteed to re-read rows, so exact repeats are dropped; a name
// read with two different amounts is kept in full because picking one would
// silently corrupt the number.
func mergeImportDrafts(drafts []domain.ImportedHoldingDraft) ([]domain.ImportedHoldingDraft, []string) {
	merged := make([]domain.ImportedHoldingDraft, 0, len(drafts))
	warnings := []string{}
	seen := make(map[string]bool, len(drafts))
	firstAmount := make(map[string]float64, len(drafts))
	warned := make(map[string]bool, len(drafts))

	for _, draft := range drafts {
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			merged = append(merged, draft)
			continue
		}
		key := normalizeImportName(name)
		dedupeKey := key + "|" + strconv.FormatFloat(draft.Amount, 'f', 2, 64)
		if seen[dedupeKey] {
			continue
		}
		seen[dedupeKey] = true

		if previous, ok := firstAmount[key]; ok {
			if !warned[key] {
				warnings = append(warnings, fmt.Sprintf(
					"%s 在不同切片里读出了不同金额（%.2f / %.2f），请核对后删掉多余的一条",
					name, previous, draft.Amount))
				warned[key] = true
			}
		} else {
			firstAmount[key] = draft.Amount
		}
		merged = append(merged, draft)
	}
	return merged, warnings
}

func normalizeImportName(value string) string {
	replacer := strings.NewReplacer(" ", "", "　", "", "-", "", "_", "")
	return strings.ToUpper(replacer.Replace(strings.TrimSpace(value)))
}
