package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func analysisWithMarketContext() domain.PortfolioAnalysis {
	r1m := -3.4
	return domain.PortfolioAnalysis{
		Holdings: []domain.AnalyzedHolding{{Code: "110011", Amount: 1000}},
		MarketContext: &domain.MarketContext{
			AsOf:        "2026-08-31 14:30",
			TopInflows:  []domain.SectorFlow{{Name: "电子", MainInflowYi: 222.06}},
			TopOutflows: []domain.SectorFlow{{Name: "银行", MainInflowYi: -80.1}},
			Index: &domain.IndexPosition{
				Symbol: "sh000300", Name: "沪深300", Date: "2026-08-31", Close: 4218.55,
				Return1M: &r1m, DrawdownPct: -4.2, PercentilePct: 92.5, WindowBars: 250,
			},
		},
	}
}

/*
The report knows what room the book is sitting in.

Every risk sentence it writes — this position is extended, that drawdown is an
opportunity, widen the watch list — is a claim about the market, and it was
making them from the holdings alone. The same concentration reads differently at
a one-year high and eighteen percent off one.
*/
func TestAnalysisPromptCarriesTheMarketContext(t *testing.T) {
	system, user, err := BuildPortfolioAnalysisMessages(analysisWithMarketContext())
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(user, `"market_context"`) {
		t.Fatalf("市场环境没有进入用户载荷:\n%s", user)
	}
	for _, want := range []string{"4218.55", "92.5", "-4.2"} {
		if !strings.Contains(user, want) {
			t.Fatalf("载荷缺少 %q:\n%s", want, user)
		}
	}
	if !strings.Contains(system, "market_context 是这本组合所处的市场环境") {
		t.Fatalf("系统提示词没有解释这个字段:\n%s", system)
	}
	if strings.Contains(system, "未取到市场环境数据") {
		t.Fatal("有数据时不该同时挂上缺失提示")
	}
}

/*
Two fences, both of which the report would otherwise walk straight through.

The day's flows describe one day; extrapolated they turn a report about a book
into a tip about a sector. And 观察清单 is the section that would quietly become
a market call — it is the one place the model is asked what to look at next.
*/
func TestAnalysisPromptFencesOffWhatTheMarketContextMayDo(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(analysisWithMarketContext())
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	for _, want := range []string{
		"当日资金流只描述当天",
		"不得预测指数点位或大盘方向",
		"观察清单",
	} {
		if !strings.Contains(system, want) {
			t.Fatalf("提示词缺少约束 %q:\n%s", want, system)
		}
	}
}

/*
No data has to be said out loud, like the other three evidence sources.

A model asked about risk with no market data supplies the market from somewhere,
and 「大盘目前处于高位」 invented out of nothing reads exactly like evidence — which
is the whole reason look_through, industry_mix and ledger each have an absent
note of their own.
*/
func TestAnalysisPromptSaysSoWhenThereIsNoMarketContext(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{
		Holdings: []domain.AnalyzedHolding{{Code: "110011", Amount: 1000}},
	})
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(system, "未取到市场环境数据") {
		t.Fatalf("缺失时必须明说:\n%s", system)
	}
	if !strings.Contains(system, "只依据持仓本身的数据作答") {
		t.Fatalf("缺失时必须给出替代指令:\n%s", system)
	}
	if strings.Contains(system, "market_context 是这本组合所处的市场环境") {
		t.Fatal("没有数据时不该同时挂上说明")
	}
}
