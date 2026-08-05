package domain

import "strings"

// IndustriesForName infers which curated industries a fund name belongs to by
// substring-matching the registry's keywords. A fund can belong to several
// (「新能源汽车」 is both), and a broad-based index fund belongs to none — that
// is not missing data, it is the honest answer: it carries no sector bet.
func IndustriesForName(name string) []Industry {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil
	}
	out := []Industry{}
	for _, ind := range Industries() {
		for _, kw := range ind.Keywords {
			if strings.Contains(trimmed, kw) {
				out = append(out, ind)
				break
			}
		}
	}
	return out
}

// CoveredIndustries is the set of industries the portfolio already has money
// in. Zero-amount positions are excluded: a fully sold holding is not exposure.
func CoveredIndustries(positions []CurrentPosition) map[string]bool {
	covered := map[string]bool{}
	for _, position := range positions {
		if position.Amount <= 0 {
			continue
		}
		for _, ind := range IndustriesForName(position.Name) {
			covered[ind.Key] = true
		}
	}
	return covered
}

// UncoveredIndustries lists the curated industries the portfolio has no
// exposure to, in registry order.
func UncoveredIndustries(positions []CurrentPosition) []Industry {
	covered := CoveredIndustries(positions)
	out := []Industry{}
	for _, ind := range Industries() {
		if !covered[ind.Key] {
			out = append(out, ind)
		}
	}
	return out
}

// SectorPickInput asks the AI which uncovered industries are worth exploring
// today. Industry.Keywords is json:"-", so the model sees key + label only and
// the search keywords stay an implementation detail.
type SectorPickInput struct {
	CoveredLabels []string       `json:"covered_labels"`
	Uncovered     []Industry     `json:"uncovered"`
	MarketContext *MarketContext `json:"market_context,omitempty"`
}

// SectorPickChoice is one industry the AI wants to explore, with its reason.
type SectorPickChoice struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

// SectorPickDraft is the AI's parsed JSON output. An empty Picks is a valid
// answer meaning "nothing worth adding today" — the prompt says so explicitly,
// because a model told to pick will always pick something.
type SectorPickDraft struct {
	Picks    []SectorPickChoice `json:"picks"`
	Warnings []string           `json:"warnings"`
}
