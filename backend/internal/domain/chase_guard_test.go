package domain

import (
	"strings"
	"testing"
)

func chaseRules() RiskRules {
	return RiskRules{
		MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 1,
		MinTradeAmount: 100, MaxNewSectorWeight: 0.10,
		ChaseTrimPct: 3, ChaseBlockPct: 5, ChaseTrimRatio: 0.5,
	}
}

func findAction(t *testing.T, actions []RecommendationAction, code string) RecommendationAction {
	t.Helper()
	for _, action := range actions {
		if action.Code == code {
			return action
		}
	}
	t.Fatalf("找不到 %s 的动作", code)
	return RecommendationAction{}
}

func TestChaseGuardBlocksBuyAboveBlockPct(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount:     10000,
		Targets:        []RecommendationTarget{{Code: "000001", TargetWeight: 0.2, Validated: true}},
		Rules:          chaseRules(),
		TodayChangePct: map[string]float64{"000001": 6.2},
	})
	got := findAction(t, actions, "000001")
	if got.Type != RecommendationActionWatch || got.Executable || got.Amount != 0 {
		t.Fatalf("当日涨 6.2%% 应转为观察，实际 %+v", got)
	}
	if got.Warning == "" {
		t.Fatal("转观察必须说明原因")
	}
	if len(warnings) == 0 {
		t.Fatal("追高拦截应进入运行 warning")
	}
}

func TestChaseGuardTrimsBuyInWarningBand(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount:     10000,
		Targets:        []RecommendationTarget{{Code: "000001", TargetWeight: 0.2, Validated: true}},
		Rules:          chaseRules(),
		TodayChangePct: map[string]float64{"000001": 3.0}, // 正好等于警戒线
	})
	got := findAction(t, actions, "000001")
	if got.Type != RecommendationActionBuy || got.Amount != 1000 {
		t.Fatalf("2000 元买入应打对折为 1000，实际 %+v", got)
	}
	if !strings.Contains(got.Warning, "缩减") {
		t.Fatalf("打折必须写在动作上，实际 %q", got.Warning)
	}
}

func TestChaseGuardLeavesUnknownAndCalmBuysAlone(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount: 10000,
		Targets: []RecommendationTarget{
			{Code: "000001", TargetWeight: 0.2, Validated: true},
			{Code: "000002", TargetWeight: 0.2, Validated: true},
		},
		Rules:          chaseRules(),
		TodayChangePct: map[string]float64{"000002": 0.4},
	})
	if got := findAction(t, actions, "000001"); got.Amount != 2000 {
		t.Fatalf("未知涨跌幅不应改金额，实际 %+v", got)
	}
	if got := findAction(t, actions, "000002"); got.Amount != 2000 {
		t.Fatalf("涨 0.4%% 不应改金额，实际 %+v", got)
	}
	var mentioned bool
	for _, warning := range warnings {
		if strings.Contains(warning, "000001") && strings.Contains(warning, "追高") {
			mentioned = true
		}
	}
	if !mentioned {
		t.Fatalf("未取到涨跌幅必须明说没做追高校验，实际 %v", warnings)
	}
}

func TestChaseGuardTurnsDustBuysIntoWatch(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount:     1500,
		Targets:        []RecommendationTarget{{Code: "000001", TargetWeight: 0.1, Validated: true}},
		Rules:          chaseRules(),
		TodayChangePct: map[string]float64{"000001": 4},
	})
	got := findAction(t, actions, "000001")
	if got.Type != RecommendationActionWatch || got.Executable {
		t.Fatalf("打折后 75 元低于最小交易额，应转观察，实际 %+v", got)
	}
}

func TestChaseGuardDoesNotTouchSells(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:      []CurrentPosition{{Code: "000001", Amount: 10000}},
		Targets:        []RecommendationTarget{{Code: "000001", TargetWeight: 0, Validated: true}},
		Rules:          chaseRules(),
		TodayChangePct: map[string]float64{"000001": 9},
	})
	got := findAction(t, actions, "000001")
	if got.Type != RecommendationActionSell || got.Amount != 10000 {
		t.Fatalf("卖出不受追高闸门影响，实际 %+v", got)
	}
}

func TestNewSectorWeightIsCapped(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount: 10000,
		Targets: []RecommendationTarget{
			{Code: "000001", TargetWeight: 0.2, Validated: true, IsNew: true, IsNewSector: true},
			{Code: "000002", TargetWeight: 0.2, Validated: true, IsNew: true, IsNewSector: true},
			{Code: "000003", TargetWeight: 0.3, Validated: true},
		},
		Rules: chaseRules(),
	})
	newSector := findAction(t, actions, "000001").Amount + findAction(t, actions, "000002").Amount
	if newSector > 1000.01 {
		t.Fatalf("新领域合计不得超过 10%%（1000 元），实际 %.2f", newSector)
	}
	if findAction(t, actions, "000003").Amount != 3000 {
		t.Fatal("非新领域标的不应被探索仓上限影响")
	}
	var capped bool
	for _, warning := range warnings {
		if strings.Contains(warning, "新领域") {
			capped = true
		}
	}
	if !capped {
		t.Fatalf("缩放必须出 warning，实际 %v", warnings)
	}
}
