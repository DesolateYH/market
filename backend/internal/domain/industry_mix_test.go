package domain

import (
	"math"
	"strings"
	"testing"
	"time"
)

func industryMixFixture() (LookThroughResult, map[string]StockIndustry, map[string]string) {
	now := time.Date(2026, 8, 17, 0, 0, 0, 0, time.UTC)
	holdings := []Holding{
		{Code: "005827", Name: "易方达蓝筹", Amount: 10000},
		{Code: "600519", Name: "贵州茅台", Amount: 4000},
		{Code: "510300", Name: "沪深300ETF", Amount: 1000},
	}
	disclosures := map[string]FundPortfolio{
		"005827": {
			FundCode:   "005827",
			ReportDate: "2026-06-30",
			Holdings: []FundHolding{
				{StockCode: "600519", StockName: "贵州茅台", WeightPct: 10},
				{StockCode: "000858", StockName: "五粮液", WeightPct: 8},
				{StockCode: "300750", StockName: "宁德时代", WeightPct: 12},
			},
		},
	}
	reasons := map[string]string{
		"600519": "",
		"510300": "上游没有 510300 的持仓披露",
	}
	look := LookThrough(holdings, disclosures, reasons, now)
	industries := map[string]StockIndustry{
		"600519": {Code: "600519", Name: "贵州茅台", Industry: "白酒Ⅱ"},
		"000858": {Code: "000858", Name: "五粮液", Industry: "白酒Ⅱ"},
		"300750": {Code: "300750", Name: "宁德时代", Industry: "电池"},
	}
	industryReasons := map[string]string{"510300": "该代码没有所属行业板块：510300"}
	return look, industries, industryReasons
}

// The two sources of industry money are different shapes: a directly held stock
// contributes all of itself, a fund contributes each disclosed line scaled by its
// weight. Both have to land in the same bucket.
func TestBuildIndustryMixCombinesDirectHoldingsAndFundDisclosures(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	byName := map[string]IndustrySlice{}
	for _, slice := range mix.Slices {
		byName[slice.Industry] = slice
	}
	// 白酒: the 4000 held outright + 10% and 8% of the fund's 10000.
	if got := byName["白酒Ⅱ"].Amount; math.Abs(got-5800) > 0.01 {
		t.Fatalf("白酒Ⅱ = %v, want 5800", got)
	}
	// 电池: 12% of the fund only.
	if got := byName["电池"].Amount; math.Abs(got-1200) > 0.01 {
		t.Fatalf("电池 = %v, want 1200", got)
	}
	if byName["白酒Ⅱ"].WeightPct < 38.6 || byName["白酒Ⅱ"].WeightPct > 38.7 {
		t.Fatalf("白酒Ⅱ weight = %v, want 5800/15000", byName["白酒Ⅱ"].WeightPct)
	}
}

// Nothing may be invented or quietly dropped: every yuan of the holdings is
// either in an industry or named as uncategorised. A mix whose parts do not add
// up reads as complete while hiding whichever slice went missing.
func TestBuildIndustryMixAccountsForEveryYuan(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	total := 0.0
	for _, slice := range mix.Slices {
		total += slice.Amount
	}
	for _, item := range mix.Uncategorized {
		total += item.Amount
	}
	if math.Abs(total-mix.TotalAmount) > 0.01 {
		t.Fatalf("slices + uncategorised = %v, holdings total = %v", total, mix.TotalAmount)
	}
	if math.Abs(mix.TotalAmount-15000) > 0.01 {
		t.Fatalf("total = %v, want 15000", mix.TotalAmount)
	}
}

// A fund discloses its top ten and nothing else. That undisclosed remainder is
// the biggest single unknown in the mix, so it is a named line rather than money
// that silently fails to appear.
func TestBuildIndustryMixNamesTheUndisclosedPartOfAFund(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	var undisclosed *UncategorizedAmount
	for i, item := range mix.Uncategorized {
		if item.Code == "005827" {
			undisclosed = &mix.Uncategorized[i]
		}
	}
	if undisclosed == nil {
		t.Fatalf("the fund's undisclosed remainder is missing: %+v", mix.Uncategorized)
	}
	// 10000 in the fund, 30% of it disclosed.
	if math.Abs(undisclosed.Amount-7000) > 0.01 {
		t.Fatalf("undisclosed = %v, want 7000", undisclosed.Amount)
	}
	if undisclosed.Reason == "" {
		t.Fatal("an uncategorised line without a reason is indistinguishable from a bug")
	}
}

// An index ETF has no industry, and the reason the classifier gave is what tells
// the user it is not a failure to retry.
func TestBuildIndustryMixCarriesTheReasonACodeHasNoIndustry(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	for _, item := range mix.Uncategorized {
		if item.Code == "510300" {
			if item.Reason == "" {
				t.Fatal("the ETF line has no reason")
			}
			if math.Abs(item.Amount-1000) > 0.01 {
				t.Fatalf("ETF amount = %v, want 1000", item.Amount)
			}
			return
		}
	}
	t.Fatalf("the ETF is missing from the uncategorised list: %+v", mix.Uncategorized)
}

// Biggest first: the question the mix answers is "what am I actually concentrated
// in", and an alphabetical list buries it.
func TestBuildIndustryMixPutsTheBiggestSliceFirst(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	if len(mix.Slices) < 2 {
		t.Fatalf("expected at least two slices, got %+v", mix.Slices)
	}
	for i := 1; i < len(mix.Slices); i++ {
		if mix.Slices[i-1].Amount < mix.Slices[i].Amount {
			t.Fatalf("slices are not ordered by amount: %+v", mix.Slices)
		}
	}
	if mix.Slices[0].Industry != "白酒Ⅱ" {
		t.Fatalf("first slice = %s, want 白酒Ⅱ", mix.Slices[0].Industry)
	}
	// The codes behind a slice are what make it checkable.
	if len(mix.Slices[0].ViaCodes) != 2 {
		t.Fatalf("白酒Ⅱ came from %v, want 600519 and 000858", mix.Slices[0].ViaCodes)
	}
}

// An empty portfolio has no mix. Answering with zero slices and a 0% denominator
// would render as "0% in everything" rather than "nothing to show".
func TestBuildIndustryMixOnAnEmptyPortfolio(t *testing.T) {
	mix := BuildIndustryMix(LookThroughResult{}, map[string]StockIndustry{}, map[string]string{})
	if len(mix.Slices) != 0 || len(mix.Uncategorized) != 0 || mix.TotalAmount != 0 {
		t.Fatalf("expected an empty mix, got %+v", mix)
	}
}

// One industry quietly becoming a third of the book is the thing this whole
// feature exists to surface, and it accumulates: four funds each modestly
// overweight 白酒 add up to a bet nobody placed on purpose.
func TestIndustryMixFlagsAnIndustryThatDominatesTheBook(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	var found *XRayFinding
	for i, finding := range mix.Findings {
		if finding.Rule == "industry_concentration" {
			found = &mix.Findings[i]
		}
	}
	if found == nil {
		t.Fatalf("白酒Ⅱ is 38.7%% of the book and nothing flagged it: %+v", mix.Findings)
	}
	if !strings.Contains(found.Title, "白酒Ⅱ") {
		t.Fatalf("finding does not name the industry: %q", found.Title)
	}
	// Linking to the codes is what makes it checkable rather than an assertion.
	if len(found.Codes) == 0 {
		t.Fatalf("finding names no codes: %+v", found)
	}
}

// The threshold is a boundary, and a rule that fires exactly at it would make
// its own test meaningless.
func TestIndustryConcentrationDoesNotFireAtTheThreshold(t *testing.T) {
	look := LookThroughResult{
		TotalAmount:   1000,
		CoveredAmount: 0,
		UncoveredFunds: []UncoveredFund{
			{Code: "600519", Amount: XRayIndustryConcentrationPct * 10, Reason: "直接持股"},
			{Code: "300750", Amount: 1000 - XRayIndustryConcentrationPct*10, Reason: "直接持股"},
		},
	}
	industries := map[string]StockIndustry{
		"600519": {Code: "600519", Industry: "白酒Ⅱ"},
		"300750": {Code: "300750", Industry: "电池"},
	}
	mix := BuildIndustryMix(look, industries, map[string]string{})

	for _, finding := range mix.Findings {
		if finding.Rule == "industry_concentration" && strings.Contains(finding.Title, "白酒") {
			t.Fatalf("fired at exactly the threshold: %q", finding.Title)
		}
	}
}

// A concentration figure derived from a fifth of the book is a different claim
// from the same number derived from all of it, and the reader has to see which
// one they are looking at before they read the number.
func TestIndustryMixWarnsFirstWhenBarelyAnythingCouldBeClassified(t *testing.T) {
	look, industries, reasons := industryMixFixture()
	mix := BuildIndustryMix(look, industries, reasons)

	if len(mix.Findings) == 0 {
		t.Fatal("expected findings")
	}
	if mix.Findings[0].Rule != "low_industry_coverage" {
		t.Fatalf("first finding is %q; the coverage caveat qualifies the rest and must lead", mix.Findings[0].Rule)
	}
}

// The finding may name what the exposure is made of, but not how it got there.
// A smoke run produced "几只基金各自略微超配同一个行业" for a book whose 白酒 was
// four fifths one directly held share — a story about a mechanism that was not
// operating. The codes are evidence; the narration was not.
func TestIndustryConcentrationDoesNotNarrateAMechanismItCannotSee(t *testing.T) {
	look := LookThroughResult{
		TotalAmount: 1000,
		UncoveredFunds: []UncoveredFund{
			{Code: "600519", Amount: 900, Reason: "直接持股"},
		},
	}
	mix := BuildIndustryMix(look, map[string]StockIndustry{
		"600519": {Code: "600519", Industry: "白酒Ⅱ"},
	}, map[string]string{})

	for _, finding := range mix.Findings {
		if finding.Rule != "industry_concentration" {
			continue
		}
		if strings.Contains(finding.Detail, "几只基金") {
			t.Fatalf("a single directly held share is not several funds: %q", finding.Detail)
		}
		if !strings.Contains(finding.Detail, "600519") {
			t.Fatalf("the finding should still name what it is made of: %q", finding.Detail)
		}
		return
	}
	t.Fatalf("expected a concentration finding: %+v", mix.Findings)
}

// The coverage finding must not name causes it cannot check. When the classifier
// upstream is unreachable every code lands uncategorised, and a detail reading
// "剩下的是基金未披露的仓位、指数 ETF 或港股美股" is then a confident explanation
// of something that did not happen. The per-item reasons are the real answer and
// they are right underneath it.
func TestLowCoverageFindingDoesNotGuessWhyTheMoneyIsUnclassified(t *testing.T) {
	look := LookThroughResult{
		TotalAmount:    1000,
		UncoveredFunds: []UncoveredFund{{Code: "600519", Amount: 1000, Reason: "直接持股"}},
	}
	mix := BuildIndustryMix(look, map[string]StockIndustry{}, map[string]string{
		"600519": "获取 600519 所属行业失败：上游返回 502",
	})

	for _, finding := range mix.Findings {
		if finding.Rule != "low_industry_coverage" {
			continue
		}
		for _, guess := range []string{"指数 ETF", "港股", "未披露"} {
			if strings.Contains(finding.Detail, guess) {
				t.Fatalf("the finding asserts a cause it cannot see (%q): %q", guess, finding.Detail)
			}
		}
		return
	}
	t.Fatalf("expected a low-coverage finding: %+v", mix.Findings)
}

// Fund codes and A-share codes share the six-digit space. 000001 is 华夏成长混合
// on the OTC side and 平安银行 on the Shenzhen board, and a fund whose disclosure
// could not be fetched arrives here looking exactly like a directly held share.
// Classified on the code alone it becomes 银行Ⅱ — a wrong industry, stated with
// the same confidence as a right one.
func TestIndustryMixWillNotFileAFundUnderAStockThatSharesItsCode(t *testing.T) {
	look := LookThroughResult{
		TotalAmount: 1000,
		UncoveredFunds: []UncoveredFund{
			{Code: "000001", Name: "华夏成长混合", Amount: 1000, Reason: "未取到该基金的持仓披露"},
		},
	}
	mix := BuildIndustryMix(look, map[string]StockIndustry{
		"000001": {Code: "000001", Name: "平安银行", Industry: "银行Ⅱ"},
	}, map[string]string{})

	if len(mix.Slices) != 0 {
		t.Fatalf("a fund was filed under a stock's industry: %+v", mix.Slices)
	}
	if len(mix.Uncategorized) != 1 || !strings.Contains(mix.Uncategorized[0].Reason, "平安银行") {
		t.Fatalf("the clash should be explained, got %+v", mix.Uncategorized)
	}
}

// The check is on disagreement, not on presence: a holding the user named the
// same thing the exchange does is the ordinary case and must still classify.
func TestIndustryMixClassifiesAHoldingWhoseNameAgrees(t *testing.T) {
	look := LookThroughResult{
		TotalAmount:    1000,
		UncoveredFunds: []UncoveredFund{{Code: "600519", Name: "贵州茅台", Amount: 1000, Reason: "直接持股"}},
	}
	mix := BuildIndustryMix(look, map[string]StockIndustry{
		"600519": {Code: "600519", Name: "贵州茅台", Industry: "白酒Ⅱ"},
	}, map[string]string{})

	if len(mix.Slices) != 1 || mix.Slices[0].Industry != "白酒Ⅱ" {
		t.Fatalf("slices = %+v", mix.Slices)
	}
}

// A partial name is agreement enough: people write 茅台 for 贵州茅台, and
// refusing those would leave most hand-typed books unclassified.
func TestIndustryMixAcceptsAShortenedName(t *testing.T) {
	look := LookThroughResult{
		TotalAmount:    1000,
		UncoveredFunds: []UncoveredFund{{Code: "600519", Name: "茅台", Amount: 1000, Reason: "直接持股"}},
	}
	mix := BuildIndustryMix(look, map[string]StockIndustry{
		"600519": {Code: "600519", Name: "贵州茅台", Industry: "白酒Ⅱ"},
	}, map[string]string{})

	if len(mix.Slices) != 1 {
		t.Fatalf("slices = %+v", mix.Slices)
	}
}

// With no name recorded there is nothing to compare, and refusing to classify
// would drop every code imported without one. It still classifies.
func TestIndustryMixClassifiesAnUnnamedHolding(t *testing.T) {
	look := LookThroughResult{
		TotalAmount:    1000,
		UncoveredFunds: []UncoveredFund{{Code: "600519", Amount: 1000, Reason: "直接持股"}},
	}
	mix := BuildIndustryMix(look, map[string]StockIndustry{
		"600519": {Code: "600519", Name: "贵州茅台", Industry: "白酒Ⅱ"},
	}, map[string]string{})

	if len(mix.Slices) != 1 {
		t.Fatalf("slices = %+v", mix.Slices)
	}
}
