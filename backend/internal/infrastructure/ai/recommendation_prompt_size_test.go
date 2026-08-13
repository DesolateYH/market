package ai

import (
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

// The failure this guards against is not a wrong answer but no answer at all:
// at 81KB the ACP agent emitted two protocol frames and went silent for the
// full stall window, every run, since 2026-08-05.
func TestRecommendationPromptDropsTheUnusedNavSeries(t *testing.T) {
	input := inputWithTrends(19, 30)

	prompt := buildRecommendationUserPrompt(input)

	if strings.Contains(prompt, "net_value_trend") {
		t.Fatal("提示词里不该再出现 net_value_trend——它一次都没被引用过，却占了一半体积")
	}
	// The scalars the prompt actually reasons from must survive.
	if !strings.Contains(prompt, "rank_in_category") || !strings.Contains(prompt, "manager") {
		t.Fatal("同一个 profile 里被真正用到的字段被误删了")
	}
}

func TestRecommendationPromptStaysWellUnderTheSizeThatHangsTheAgent(t *testing.T) {
	// 19 holdings is the production book that reproduced the hang.
	prompt := buildRecommendationUserPrompt(inputWithTrends(19, 30))

	// 81KB hung; 4.7KB answered in 30s. Half the failing size is a bound with
	// real headroom that still fails loudly if the payload creeps back up.
	const budget = 40 << 10
	if len(prompt) > budget {
		t.Fatalf("提示词 %d B 超出预算 %d B——ACP agent 在 81KB 时会直接哑掉", len(prompt), budget)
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
