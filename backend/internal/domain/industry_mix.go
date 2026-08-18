package domain

import (
	"fmt"
	"sort"
	"strings"
)

// industryViaCodeLimit is how many contributing codes a slice carries. The point
// of listing them is to make the number checkable, not to reprint the portfolio.
const industryViaCodeLimit = 5

// IndustrySlice is one industry's share of the portfolio.
type IndustrySlice struct {
	Industry string  `json:"industry"`
	Amount   float64 `json:"amount"`
	// WeightPct is over the whole holdings total, including money that could not
	// be classified — so the slices and the uncategorised lines add to 100%.
	// Over the classified money instead, a portfolio 90% in ETFs would report
	// itself as "100% 白酒" on the strength of its last 10%.
	WeightPct float64 `json:"weight_pct"`
	// ViaCodes names the biggest contributors, so the figure can be checked
	// against the holdings rather than taken on faith.
	ViaCodes []string `json:"via_codes"`
}

// UncategorizedAmount is money with no industry, and why.
type UncategorizedAmount struct {
	// Code is the holding or stock it came from. For a fund's undisclosed
	// remainder it is the fund's own code.
	Code   string  `json:"code,omitempty"`
	Name   string  `json:"name,omitempty"`
	Amount float64 `json:"amount"`
	Reason string  `json:"reason"`
}

// IndustryMix is where a portfolio's money actually sits by industry, seen
// through its funds.
//
// Every figure shares one denominator — the holdings total, cash excluded — and
// the money that could not be classified is listed rather than dropped. A mix
// that quietly renormalises over what it managed to classify would describe a
// portfolio that is mostly index ETFs as heavily concentrated in whatever its
// one stock holding happens to be.
type IndustryMix struct {
	TotalAmount      float64               `json:"total_amount"`
	ClassifiedAmount float64               `json:"classified_amount"`
	Slices           []IndustrySlice       `json:"slices"`
	Uncategorized    []UncategorizedAmount `json:"uncategorized"`
	// Findings are the shapes worth knowing about, same vocabulary as the
	// look-through's X-ray: a concentration nobody chose is the whole reason to
	// compute a mix rather than list it.
	Findings []XRayFinding `json:"findings"`
	Caveats  []string      `json:"caveats"`
}

// WithEmptyLists replaces nil slices with empty ones.
//
// The three lists are mapped over by the client without a guard, so a mix that
// never went through BuildIndustryMix — an error path, an unconfigured
// dependency — would serialize as null and crash the card instead of rendering
// an empty one. Normalising at the boundary covers every producer, present and
// future, rather than each of them remembering.
func (m IndustryMix) WithEmptyLists() IndustryMix {
	if m.Slices == nil {
		m.Slices = []IndustrySlice{}
	}
	if m.Uncategorized == nil {
		m.Uncategorized = []UncategorizedAmount{}
	}
	if m.Findings == nil {
		m.Findings = []XRayFinding{}
	}
	if m.Caveats == nil {
		m.Caveats = []string{}
	}
	return m
}

// BuildIndustryMix folds a look-through and a set of classifications into one
// industry breakdown.
//
// Money arrives from two shapes that must not be mixed up: a directly held stock
// contributes all of itself, while a fund contributes each disclosed line scaled
// by that line's weight in the fund. The two are disjoint by construction —
// anything with a usable disclosure was looked through, anything else is a
// holding in its own right — so nothing is counted twice.
func BuildIndustryMix(look LookThroughResult, industries map[string]StockIndustry, reasons map[string]string) IndustryMix {
	mix := IndustryMix{
		TotalAmount:   look.TotalAmount,
		Slices:        []IndustrySlice{},
		Uncategorized: []UncategorizedAmount{},
		Findings:      []XRayFinding{},
	}
	if look.TotalAmount <= 0 {
		return mix
	}
	mix.Caveats = industryMixCaveats()

	type accumulator struct {
		amount float64
		codes  []codeAmount
	}
	byIndustry := map[string]*accumulator{}

	add := func(code string, amount float64) bool {
		classified, ok := industries[NormalizeCode(code)]
		if !ok || classified.Industry == "" {
			return false
		}
		acc := byIndustry[classified.Industry]
		if acc == nil {
			acc = &accumulator{}
			byIndustry[classified.Industry] = acc
		}
		acc.amount += amount
		acc.codes = append(acc.codes, codeAmount{code: NormalizeCode(code), amount: amount})
		return true
	}

	disclosed := 0.0
	for _, stock := range look.Stocks {
		disclosed += stock.Amount
		if !add(stock.StockCode, stock.Amount) {
			mix.Uncategorized = append(mix.Uncategorized, UncategorizedAmount{
				Code:   stock.StockCode,
				Name:   stock.StockName,
				Amount: stock.Amount,
				Reason: classificationReason(reasons, stock.StockCode),
			})
		}
	}

	// Everything the look-through could not see into: a directly held stock lands
	// here too, and is classified on its own code rather than treated as a fund
	// with no disclosure.
	for _, uncovered := range look.UncoveredFunds {
		if clash := nameClash(uncovered.Name, industries[NormalizeCode(uncovered.Code)]); clash != "" {
			mix.Uncategorized = append(mix.Uncategorized, UncategorizedAmount{
				Code:   uncovered.Code,
				Name:   uncovered.Name,
				Amount: uncovered.Amount,
				Reason: clash,
			})
			continue
		}
		if add(uncovered.Code, uncovered.Amount) {
			continue
		}
		reason := uncovered.Reason
		if named := reasons[NormalizeCode(uncovered.Code)]; named != "" {
			reason = named
		}
		mix.Uncategorized = append(mix.Uncategorized, UncategorizedAmount{
			Code:   uncovered.Code,
			Name:   uncovered.Name,
			Amount: uncovered.Amount,
			Reason: reason,
		})
	}

	// What the funds hold beyond their disclosed top ten. It is usually the
	// largest single unknown in the mix, and a mix that omits it presents a
	// third of a portfolio as if it were all of it.
	if remainder := look.CoveredAmount - disclosed; remainder > 0.005 {
		mix.Uncategorized = append(mix.Uncategorized, UncategorizedAmount{
			Code:   undisclosedFundCode(look),
			Name:   "基金未披露部分",
			Amount: round2(remainder),
			Reason: fmt.Sprintf("基金只披露十大重仓，已披露部分平均占其净值 %.1f%%，其余仓位无从归类", look.WeightedCoveragePct),
		})
	}

	for industry, acc := range byIndustry {
		mix.Slices = append(mix.Slices, IndustrySlice{
			Industry:  industry,
			Amount:    round2(acc.amount),
			WeightPct: round2(acc.amount / look.TotalAmount * 100),
			ViaCodes:  topCodes(acc.codes),
		})
		mix.ClassifiedAmount += acc.amount
	}
	mix.ClassifiedAmount = round2(mix.ClassifiedAmount)
	// Biggest first: the question is what the portfolio is concentrated in, and
	// any other order buries the answer. Ties break on the name so the order is
	// stable across requests rather than following map iteration.
	sort.Slice(mix.Slices, func(i, j int) bool {
		if mix.Slices[i].Amount != mix.Slices[j].Amount {
			return mix.Slices[i].Amount > mix.Slices[j].Amount
		}
		return mix.Slices[i].Industry < mix.Slices[j].Industry
	})
	sort.SliceStable(mix.Uncategorized, func(i, j int) bool {
		return mix.Uncategorized[i].Amount > mix.Uncategorized[j].Amount
	})
	mix.Findings = industryFindings(mix)
	return mix
}

// industryFindings runs the concentration rules over a finished mix.
//
// Coverage comes first and for the same reason it does in the X-ray: "38% in
// 白酒" derived from a fifth of the book is a different claim from the same
// number derived from all of it, and the reader has to know which one they are
// looking at before they read the number.
func industryFindings(mix IndustryMix) []XRayFinding {
	findings := []XRayFinding{}
	if mix.TotalAmount <= 0 {
		return findings
	}
	coverage := mix.ClassifiedAmount / mix.TotalAmount * 100
	if coverage < XRayLowIndustryCoveragePct {
		findings = append(findings, XRayFinding{
			Rule:     "low_industry_coverage",
			Severity: XRaySeverityInfo,
			Title:    fmt.Sprintf("只有 %.0f%% 的持仓能归到行业", coverage),
			// Deliberately no list of causes: when the classifier upstream is
			// down every code lands here, and "基金未披露 / 指数 ETF / 港股美股"
			// would then be a confident explanation of something that did not
			// happen. Each uncategorised line carries its own reason.
			Detail: fmt.Sprintf(
				"下面的行业占比只描述这 %.0f%%；没归上类的部分逐项列出，各有各的原因。"+
					"它是「看不见」而不是「没有暴露」。", coverage),
		})
	}
	for _, slice := range mix.Slices {
		if slice.WeightPct <= XRayIndustryConcentrationPct {
			continue
		}
		findings = append(findings, XRayFinding{
			Rule:     "industry_concentration",
			Severity: XRaySeverityWarning,
			Title:    fmt.Sprintf("单一行业占比 %.1f%%：%s", slice.WeightPct, slice.Industry),
			Detail:   concentrationDetail(slice),
			Codes:    append([]string{}, slice.ViaCodes...),
		})
	}
	return findings
}

type codeAmount struct {
	code   string
	amount float64
}

// topCodes merges a code with itself before ranking. A stock held outright and
// also disclosed by a fund arrives twice; listing it twice would read as two
// different positions in the same industry.
func topCodes(codes []codeAmount) []string {
	merged := map[string]float64{}
	order := []string{}
	for _, item := range codes {
		if _, seen := merged[item.code]; !seen {
			order = append(order, item.code)
		}
		merged[item.code] += item.amount
	}
	sort.SliceStable(order, func(i, j int) bool { return merged[order[i]] > merged[order[j]] })
	if len(order) > industryViaCodeLimit {
		order = order[:industryViaCodeLimit]
	}
	return order
}

// concentrationDetail describes what the exposure is made of without asserting
// how it got there. An earlier version narrated "several funds each modestly
// overweight the same sector", which is the interesting case but not always the
// case: a book whose 白酒 is four fifths one directly held share is a deliberate
// position, and telling its owner it accumulated behind their back is wrong.
func concentrationDetail(slice IndustrySlice) string {
	codes := strings.Join(slice.ViaCodes, "、")
	if len(slice.ViaCodes) <= 1 {
		return fmt.Sprintf("全部来自 %s，超过 %.0f%% 阈值。",
			codes, XRayIndustryConcentrationPct)
	}
	return fmt.Sprintf("由 %s 等 %d 个代码合计而成，超过 %.0f%% 阈值。单看其中任何一只都不显眼，叠起来才是这个数。",
		codes, len(slice.ViaCodes), XRayIndustryConcentrationPct)
}

// nameClash reports why a holding must not be filed under the industry the
// exchange returned for its code, or "" when there is no reason to doubt it.
//
// Fund codes and A-share codes share the six-digit space: 000001 is 华夏成长混合
// on the OTC side and 平安银行 on the Shenzhen board. A fund whose disclosure
// could not be fetched arrives among the uncovered holdings looking exactly like
// a directly held share, and classifying it on the code alone files it under
// 银行Ⅱ — wrong, and stated as confidently as a right answer.
//
// The names are the available evidence. Agreement is checked loosely in both
// directions because people write 茅台 for 贵州茅台; with no name recorded there
// is nothing to compare and the classification stands, which is the best that
// can be done for a code imported without one.
func nameClash(holdingName string, classified StockIndustry) string {
	holding := strings.TrimSpace(holdingName)
	exchange := strings.TrimSpace(classified.Name)
	if holding == "" || exchange == "" || classified.Industry == "" {
		return ""
	}
	if NamesAgree(holding, exchange) {
		return ""
	}
	return fmt.Sprintf("代码 %s 在交易所是「%s」，与记录的「%s」对不上（场外基金和 A 股共用 6 位代码），未归类以免归错行业",
		classified.Code, exchange, holding)
}

// NamesAgree reports whether two names for the same code plausibly describe the
// same instrument. Containment in either direction, because people write 茅台
// for 贵州茅台; an unknown name on either side agrees with anything, since there
// is then nothing to contradict.
func NamesAgree(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return true
	}
	return strings.Contains(a, b) || strings.Contains(b, a)
}

// classificationReason prefers what the classifier said over a generic line: an
// index ETF having no industry is a fact about the instrument, and reads very
// differently from "could not reach the upstream".
func classificationReason(reasons map[string]string, code string) string {
	if reason := reasons[NormalizeCode(code)]; reason != "" {
		return reason
	}
	return "未能归类到行业板块"
}

// undisclosedFundCode names the fund behind the remainder when there is exactly
// one; with several, the line is about all of them and carries no single code.
func undisclosedFundCode(look LookThroughResult) string {
	seen := map[string]bool{}
	codes := []string{}
	for _, stock := range look.Stocks {
		for _, fund := range stock.ViaFunds {
			if !seen[fund] {
				seen[fund] = true
				codes = append(codes, fund)
			}
		}
	}
	if len(codes) == 1 {
		return codes[0]
	}
	return ""
}

func industryMixCaveats() []string {
	return []string{
		"行业按东方财富的行业板块归类，一个代码只归一个行业。",
		"基金按各自披露的十大重仓拆分，未披露的仓位单列在「无法归类」里，不参与行业占比。",
		"占比的分母是全部持仓金额（不含现金），所以各行业与「无法归类」加起来是 100%。",
	}
}

// TopIndustry is the largest single industry slice, and whether there is an
// answer at all.
//
// It refuses when the classification covers less than XRayLowIndustryCoveragePct
// of the book. Weights here are over the whole holdings total, so an unreachable
// classifier puts every yuan into Uncategorized and the largest slice reads 0% —
// a "warn above 25%" rule would then go permanently quiet rather than fail
// loudly, and a silent alert is worse than no alert.
func TopIndustry(mix IndustryMix) (IndustrySlice, bool) {
	if mix.TotalAmount <= 0 || len(mix.Slices) == 0 {
		return IndustrySlice{}, false
	}
	if mix.ClassifiedAmount/mix.TotalAmount*100 < XRayLowIndustryCoveragePct {
		return IndustrySlice{}, false
	}
	top := mix.Slices[0]
	for _, slice := range mix.Slices[1:] {
		if slice.WeightPct > top.WeightPct {
			top = slice
		}
	}
	return top, true
}
