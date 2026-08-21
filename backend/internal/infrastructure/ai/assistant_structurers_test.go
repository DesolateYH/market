package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

func extractRequest(message string) application.AssistantExtractRequest {
	return application.AssistantExtractRequest{
		Message: message,
		Today:   "2026-08-20",
		Book: domain.Portfolio{ID: "p1", Name: "主组合", CashAmount: 500, Holdings: []domain.Holding{
			{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000},
		}},
		Index: application.AssistantIndex{Books: []application.AssistantBook{
			{ID: "p1", Name: "主组合", Codes: []string{"110022"}},
		}},
	}
}

func TestTradeExtractorReadsTheFields(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"trades":[{"code":"110022","name":"易方达消费","side":"buy","trade_date":"2026-08-19","amount":1000,"shares":500,"fee":1.5,"note":"定投"}]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022，500 份，手续费 1.5"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Trade: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("trades = %+v", got)
	}
	if got[0].Code != "110022" || got[0].Side != domain.TradeSideBuy || got[0].Amount != 1000 {
		t.Fatalf("trade = %+v", got[0])
	}
	if got[0].Shares == nil || *got[0].Shares != 500 {
		t.Fatalf("shares = %v", got[0].Shares)
	}
}

// 一句话里可以有好几笔。以前抽取器只返回一笔，另一笔**静默消失**——用户确认完那张卡，
// 以为两笔都记上了。
func TestTradeExtractorReadsEveryTradeInOneSentence(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"trades":[
		{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000},
		{"code":"005827","side":"sell","trade_date":"2026-08-18","amount":500}
	]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).Trade(context.Background(),
		extractRequest("昨天买了 1000 块 110022，前天卖了 500 块 005827"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Trade: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("trades = %+v, want both", got)
	}
	if got[1].Code != "005827" || got[1].Side != domain.TradeSideSell {
		t.Fatalf("second trade = %+v", got[1])
	}
}

// 模型忽略了外层包装、直接吐一个流水对象时，照样读得出来——否则一次格式漂移就等于
// 整轮作废。
func TestTradeExtractorAcceptsABareTradeObject(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Trade: %v", err)
	}
	if len(got) != 1 || got[0].Code != "110022" {
		t.Fatalf("trades = %+v", got)
	}
}

// 上限印在提示词里，超了就截断并说明——一份看起来完整的截断清单比一份短清单更糟。
func TestTradeExtractorStopsAtTheCap(t *testing.T) {
	rows := make([]string, 0, MaxAssistantTradesPerTurn+3)
	for i := 0; i < MaxAssistantTradesPerTurn+3; i++ {
		rows = append(rows, `{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":100}`)
	}
	gen := &fakeRouterGenerator{reply: `{"trades":[` + strings.Join(rows, ",") + `]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("买了很多笔"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Trade: %v", err)
	}
	if len(got) != MaxAssistantTradesPerTurn {
		t.Fatalf("trades = %d, want %d", len(got), MaxAssistantTradesPerTurn)
	}
}

// 份额没说就是「未记录」，不是 0——流水的摊销把 0 和未知当两件事。
func TestTradeExtractorLeavesAnAbsentShareCountNil(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}`}
	got, _ := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022"), domain.AIConfig{})
	if len(got) != 1 {
		t.Fatalf("trades = %+v", got)
	}
	if got[0].Shares != nil {
		t.Fatalf("shares = %v, want nil", *got[0].Shares)
	}
}

// 模型不许自己猜今天几号，否则「昨天」会解析到别的日子上去。
func TestTradeExtractorPromptCarriesTodayAndTheMessage(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022"), domain.AIConfig{}); err != nil {
		t.Fatalf("Trade: %v", err)
	}
	for _, want := range []string{"2026-08-20", "昨天买了 1000 块 110022"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
}

func TestTradeExtractorFailsOnUnparseableOutput(t *testing.T) {
	gen := &fakeRouterGenerator{reply: "买入 110022 一千块"}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("x"), domain.AIConfig{}); err == nil {
		t.Fatal("expected an error for output that is not JSON")
	}
}

func TestHoldingsExtractorReadsAPatch(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[{"code":"110022","amount":11000}]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("把 110022 改成 11000"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Holdings: %v", err)
	}
	if len(got.Patches) != 1 || got.Patches[0].Amount == nil || *got.Patches[0].Amount != 11000 {
		t.Fatalf("patches = %+v", got.Patches)
	}
	// 没提到成本就不许动它。
	if got.Patches[0].CostAmount != nil {
		t.Fatalf("cost was set without being asked: %v", *got.Patches[0].CostAmount)
	}
}

// 改持仓要看得见这本账现在有什么，否则模型无从判断改的是哪一行。
func TestHoldingsExtractorPromptCarriesTheBooksRows(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[]}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("改一下"), domain.AIConfig{}); err != nil {
		t.Fatalf("Holdings: %v", err)
	}
	for _, want := range []string{"110022", "10000"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
}

func TestHoldingsExtractorReadsARemoval(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[{"code":"110022","remove":true}]}`}
	got, _ := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("把 110022 删掉"), domain.AIConfig{})
	if len(got.Patches) != 1 || !got.Patches[0].Remove {
		t.Fatalf("patches = %+v", got.Patches)
	}
}

func TestWatchlistExtractorReadsTheItems(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"name":"候选池","items":[{"code":"600519","note":"等回调"}]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Watchlist(context.Background(), extractRequest("把茅台加进候选池，等回调"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Watchlist: %v", err)
	}
	if got.Name != "候选池" || len(got.Items) != 1 || got.Items[0].Code != "600519" {
		t.Fatalf("watchlist = %+v", got)
	}
}

func TestAlertExtractorReadsTheRule(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"name":"茅台跌破 1600","metric":"holding_price_abs","comparator":"lt","threshold":1600,"code":"600519","severity":"warning"}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Alert(context.Background(), extractRequest("茅台跌破 1600 提醒我"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Alert: %v", err)
	}
	if got.Rule.Name != "茅台跌破 1600" || got.Rule.Metric != domain.MetricHoldingPriceAbs {
		t.Fatalf("rule = %+v", got.Rule)
	}
	if got.Rule.Comparator != domain.ComparatorLT || got.Rule.Threshold != 1600 {
		t.Fatalf("rule = %+v", got.Rule)
	}
}

// 告警的可选指标是一份固定清单，prompt 必须把它列出来，否则模型会编一个指标名，
// 而 ValidateAlertRule 只会给出一句「未知指标」，用户看不出该怎么改。
func TestAlertExtractorPromptListsTheMetrics(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"name":"x","metric":"holding_price_abs","comparator":"lt","threshold":1}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Alert(context.Background(), extractRequest("x"), domain.AIConfig{}); err != nil {
		t.Fatalf("Alert: %v", err)
	}
	for _, want := range []string{"holding_price_abs", "holding_gain_pct", "portfolio_drawdown_pct"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt does not list %q:\n%s", want, gen.gotUser)
		}
	}
}

// 加一行和改一行必须由句子决定，不能由「这个代码在不在持仓里」推断——代码打错就会
// 悄悄变成一个新仓位，而不是报错。
func TestHoldingsExtractorReadsAnAddedRow(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[{"code":"161725","add":true,"amount":4000,"name":"招商中证白酒"}]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("把 161725 加进来，4000 块"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Holdings: %v", err)
	}
	if len(got.Patches) != 1 {
		t.Fatalf("patches = %+v", got.Patches)
	}
	if !got.Patches[0].Add || got.Patches[0].Name != "招商中证白酒" {
		t.Fatalf("patch = %+v", got.Patches[0])
	}
}

func TestHoldingsExtractorPromptExplainsWhenToAdd(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[]}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("x"), domain.AIConfig{}); err != nil {
		t.Fatalf("Holdings: %v", err)
	}
	for _, want := range []string{"加一行新的", "已经在持仓里的代码**不要**用 add"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
}

// 「关掉」不能被读成「删掉」，也不能在没提开关时把 enabled 填成 false——那会把它
// 碰到的每条规则都关掉。
func TestAlertPatchExtractorReadsTheSwitchAndTheThreshold(t *testing.T) {
	req := extractRequest("把回撤提醒关掉，阈值改成 3")
	req.Index.AlertRules = []application.AssistantRule{{ID: "r1", Name: "回撤提醒", Enabled: true}}
	gen := &fakeRouterGenerator{reply: `{"rule_id":"r1","rule_name":"回撤提醒","enabled":false,"threshold":3}`}

	got, err := NewAssistantExtractorsWithGenerator(gen).AlertPatch(context.Background(), req, domain.AIConfig{})
	if err != nil {
		t.Fatalf("AlertPatch: %v", err)
	}
	if got.RuleID != "r1" || got.Enabled == nil || *got.Enabled {
		t.Fatalf("patch = %+v", got)
	}
	if got.Threshold == nil || *got.Threshold != 3 {
		t.Fatalf("threshold = %v", got.Threshold)
	}
	// 规则清单要带 id 和当前状态进 prompt，否则模型只能猜是哪一条。
	for _, want := range []string{"id=r1", "名称=回撤提醒", "已开启"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
}

func TestAlertPatchExtractorLeavesAnUnmentionedSwitchNil(t *testing.T) {
	req := extractRequest("把回撤提醒的阈值改成 3")
	req.Index.AlertRules = []application.AssistantRule{{ID: "r1", Name: "回撤提醒", Enabled: true}}
	gen := &fakeRouterGenerator{reply: `{"rule_id":"r1","threshold":3}`}

	got, _ := NewAssistantExtractorsWithGenerator(gen).AlertPatch(context.Background(), req, domain.AIConfig{})
	if got.Enabled != nil {
		t.Fatalf("enabled = %v, want nil — a false here would switch the rule off", *got.Enabled)
	}
}

// 编出来的 rule id 指向的是一条不存在的规则，或者别人的规则。丢掉，让界面去问。
func TestAlertPatchExtractorClearsARuleIDTheIndexDoesNotContain(t *testing.T) {
	req := extractRequest("把那个提醒关掉")
	req.Index.AlertRules = []application.AssistantRule{{ID: "r1", Name: "回撤提醒", Enabled: true}}
	gen := &fakeRouterGenerator{reply: `{"rule_id":"r-made-up","enabled":false}`}

	got, _ := NewAssistantExtractorsWithGenerator(gen).AlertPatch(context.Background(), req, domain.AIConfig{})
	if got.RuleID != "" {
		t.Fatalf("rule id = %q, want it cleared", got.RuleID)
	}
}
