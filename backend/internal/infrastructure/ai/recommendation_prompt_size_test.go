package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// navTrend is the shape the upstream actually returns: a month of daily points
// per holding.
func navTrend(points int) []domain.FundNetValuePoint {
	out := make([]domain.FundNetValuePoint, 0, points)
	for i := 0; i < points; i++ {
		out = append(out, domain.FundNetValuePoint{Date: "2026-07-01", NetValue: 1.2345})
	}
	return out
}

func inputWithTrends(holdings, points int) domain.RecommendationInput {
	quotes := make([]domain.AnalyzedHolding, 0, holdings)
	for i := 0; i < holdings; i++ {
		quotes = append(quotes, domain.AnalyzedHolding{
			Code:   "11002" + string(rune('0'+i%10)),
			Amount: 10000,
			Quote: domain.AssetQuote{
				Code: "110022", Name: "易方达消费",
				Profile: &domain.FundProfile{
					Manager:        "张三",
					RankInCategory: 12,
					NetValueTrend:  navTrend(points),
				},
			},
		})
	}
	return domain.RecommendationInput{Quotes: quotes}
}

// Neither prompt reads the series, so shipping 21.5KB of it was pure freight.
func TestRecommendationPromptDropsTheUnusedNavSeries(t *testing.T) {
	input := inputWithTrends(19, 30)

	prompt := buildRecommendationTargetsPrompt(input)

	if strings.Contains(prompt, "net_value_trend") {
		t.Fatal("提示词里不该再出现 net_value_trend——它一次都没被引用过，却占了一半体积")
	}
	// The scalars the prompt actually reasons from must survive.
	if !strings.Contains(prompt, "rank_in_category") || !strings.Contains(prompt, "manager") {
		t.Fatal("同一个 profile 里被真正用到的字段被误删了")
	}
}

func TestRecommendationPromptStaysWithinItsPayloadBudget(t *testing.T) {
	// 19 holdings is the production book that reproduced the hang.
	prompt := buildRecommendationTargetsPrompt(inputWithTrends(19, 30))

	// Not a hang threshold — the ask endpoint answers at 82KB. This just keeps
	// the payload from silently regrowing the 21.5KB of series nothing reads.
	const budget = 40 << 10
	if len(prompt) > budget {
		t.Fatalf("提示词 %d B 超出预算 %d B——大概率是又有不被引用的原始序列混了进来", len(prompt), budget)
	}
}

// Profile is a pointer shared with the caller's quotes: nilling the series in
// place would blank it for the shortlist's drawdown maths and for the persisted
// run input.
func TestTrimForPromptLeavesTheCallersQuotesIntact(t *testing.T) {
	input := inputWithTrends(3, 30)

	trimForPrompt(input)

	for i, holding := range input.Quotes {
		if len(holding.Quote.Profile.NetValueTrend) != 30 {
			t.Fatalf("第 %d 个持仓的净值序列被就地清空了，调用方的数据被污染", i)
		}
	}
}

func TestTrimForPromptToleratesMissingProfiles(t *testing.T) {
	input := domain.RecommendationInput{Quotes: []domain.AnalyzedHolding{
		{Code: "110022", Quote: domain.AssetQuote{Code: "110022"}},
		{Code: "005827", Quote: domain.AssetQuote{Code: "005827", Profile: &domain.FundProfile{}}},
	}}

	if got := trimForPrompt(input); len(got.Quotes) != 2 {
		t.Fatalf("没有 profile 的持仓不应被丢掉，得到 %d 条", len(got.Quotes))
	}
}

// The split is the actual fix for the hang: one call decides, the other
// explains. Pinning the call count keeps a future refactor from quietly
// merging them back into the single prompt that stopped answering.
func TestRecommendTargetsDecidesAndExplainsInSeparateCalls(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{
		`{"targets":[{"code":"110022","target_weight":0.3}],"warnings":[]}`,
		"# 调仓报告\n结论。",
	}}

	draft, err := NewRecommendationStructurerWithGenerator(gen).
		RecommendTargets(context.Background(), domain.RecommendationInput{}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	if len(gen.calls) != 2 {
		t.Fatalf("期望决策与报告分两次调用，得到 %d 次", len(gen.calls))
	}
	if strings.Contains(gen.calls[0].user, "写一份 Markdown 报告") {
		t.Fatal("第一次调用不应再要求写报告")
	}
	if !strings.Contains(gen.calls[1].user, "已定目标仓位") || !strings.Contains(gen.calls[1].user, "110022") {
		t.Fatal("第二次调用必须拿到已经定好的目标仓位，而不是重新决策")
	}
	if len(draft.Targets) != 1 || draft.Report == "" {
		t.Fatalf("两半都应进到结果里: %+v", draft)
	}
}

// Targets are the executable half. A failed write-up costs the explanation, not
// the trades — and it says so rather than returning a blank report.
func TestRecommendTargetsKeepsTheTargetsWhenTheReportCallFails(t *testing.T) {
	gen := &scriptedGenerator{
		responses: []string{`{"targets":[{"code":"110022","target_weight":0.3}],"warnings":[]}`, ""},
		errAt:     2,
	}

	draft, err := NewRecommendationStructurerWithGenerator(gen).
		RecommendTargets(context.Background(), domain.RecommendationInput{}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("报告失败不应让整次建议失败: %v", err)
	}
	if len(draft.Targets) != 1 {
		t.Fatalf("目标仓位应保留: %+v", draft.Targets)
	}
	if draft.Report != "" {
		t.Fatalf("报告应为空而不是半截: %q", draft.Report)
	}
	joined := strings.Join(draft.Warnings, " ")
	if !strings.Contains(joined, "报告生成失败") {
		t.Fatalf("必须说明报告缺席的原因，得到 %v", draft.Warnings)
	}
}

// The rebalance is told where the book's money already sits, so it does not
// pile into a sector the book is already concentrated in. The concentration
// findings are the actionable half and have to survive the trim.
func TestRecommendationPromptCarriesTheIndustryMixAndItsRule(t *testing.T) {
	input := inputWithTrends(2, 5)
	input.IndustryMix = &domain.IndustryMix{
		TotalAmount:      20000,
		ClassifiedAmount: 9000,
		Slices:           []domain.IndustrySlice{{Industry: "白酒Ⅱ", Amount: 9000, WeightPct: 45, ViaCodes: []string{"600519"}}},
		Findings: []domain.XRayFinding{
			{Rule: "industry_concentration", Severity: "warning", Title: "单一行业占比 45.0%：白酒Ⅱ"},
		},
	}
	prompt := buildRecommendationTargetsPrompt(input)

	for _, want := range []string{"白酒Ⅱ", "industry_mix", "不得再加仓"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt is missing %q", want)
		}
	}
}

// The per-code uncategorised list is the longest part of the mix and answers a
// question the rebalance is not being asked. The classified share already says
// "there is money here I cannot see", which is the part that changes a decision.
func TestRecommendationPromptDropsTheUncategorizedDetail(t *testing.T) {
	uncategorized := make([]domain.UncategorizedAmount, 0, 40)
	for i := 0; i < 40; i++ {
		uncategorized = append(uncategorized, domain.UncategorizedAmount{
			Code: "00070" + string(rune('0'+i%10)), Amount: 100,
			Reason: "该代码没有所属行业板块，属于港股或海外标的，无法归入 A 股行业板块",
		})
	}
	slices := make([]domain.IndustrySlice, 0, 20)
	for i := 0; i < 20; i++ {
		slices = append(slices, domain.IndustrySlice{Industry: "行业" + string(rune('A'+i)), Amount: float64(100 - i), WeightPct: float64(20 - i)})
	}
	input := inputWithTrends(1, 1)
	input.IndustryMix = &domain.IndustryMix{TotalAmount: 20000, ClassifiedAmount: 9000, Slices: slices, Uncategorized: uncategorized}

	prompt := buildRecommendationTargetsPrompt(input)

	if strings.Contains(prompt, "无法归入 A 股行业板块") {
		t.Fatal("the uncategorised detail reached the prompt")
	}
	// Slices are ordered biggest first, so the tail is what gets dropped.
	if !strings.Contains(prompt, "行业A") || strings.Contains(prompt, "行业T") {
		t.Fatal("expected the biggest slices kept and the tail dropped")
	}
	// The caller's own struct must not be mutated by the trim.
	if len(input.IndustryMix.Uncategorized) != 40 || len(input.IndustryMix.Slices) != 20 {
		t.Fatalf("trimForPrompt mutated its input: %d/%d", len(input.IndustryMix.Uncategorized), len(input.IndustryMix.Slices))
	}
}

// codeBases builds n per-code ledger lines, the shape a long-running book has.
func codeBases(n int) []domain.CodeBasis {
	out := make([]domain.CodeBasis, 0, n)
	for i := 0; i < n; i++ {
		banked := float64(i * 10)
		out = append(out, domain.CodeBasis{
			Code: "11002" + string(rune('0'+i%10)), BuyAmount: float64(10000 + i),
			SellAmount: float64(i * 100), RealizedPnL: &banked, TradeCount: 4,
		})
	}
	return out
}

// The rebalance was told what the book holds and never what it cost or what was
// already taken off the table. "You sold this in March" and "you are 30% down on
// this one" are both decisions inputs, and both were invisible.
func TestRebalancePromptCarriesTheLedger(t *testing.T) {
	input := inputWithTrends(3, 5)
	banked := -1200.0
	input.Ledger = &domain.LedgerBasis{
		RealizedPnL: -1200, NetInvested: 20000,
		ByCode: []domain.CodeBasis{{Code: "110022", BuyAmount: 30000, RealizedPnL: &banked, TradeCount: 6}},
		ByYear: []domain.YearlyRealized{{Year: "2026", RealizedPnL: -1200, RealizingCount: 3}},
	}

	prompt := buildRecommendationTargetsPrompt(input)
	if !strings.Contains(prompt, "net_invested") {
		t.Fatalf("ledger did not reach the prompt:\n%s", prompt)
	}
	// The year breakdown answers a question nobody is asking here: the rebalance
	// needs the cost position, not a tax table.
	if strings.Contains(prompt, "by_year") {
		t.Fatal("by_year is freight in this prompt — it changes no target weight")
	}
}

// A book that has traded a hundred codes over five years would otherwise ship a
// hundred lines the prompt cannot act on. Biggest money first is the defensible
// cut: those are the positions a target weight is actually about.
func TestRebalancePromptBoundsTheLedgerByMoney(t *testing.T) {
	input := inputWithTrends(3, 5)
	input.Ledger = &domain.LedgerBasis{ByCode: codeBases(80)}

	prompt := buildRecommendationTargetsPrompt(input)
	// The largest buy_amount is the last one generated; it has to survive the cut.
	if !strings.Contains(prompt, "10079") {
		t.Fatalf("the biggest position was cut:\n%s", prompt)
	}
	if strings.Contains(prompt, "\"buy_amount\": 10000,") {
		t.Fatal("the smallest position should have been cut")
	}
}

// Same guard as the industry mix: a model given holdings and no ledger will
// narrate trading history from nothing, and here it would justify a target weight
// with it.
func TestRebalancePromptSaysThereIsNoLedger(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(inputWithTrends(3, 5))

	if !strings.Contains(prompt, "未提供交易流水") {
		t.Fatalf("prompt does not say the ledger is missing:\n%s", prompt)
	}
}
