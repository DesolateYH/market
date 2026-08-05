# 新领域探索 + 当日追高闸门 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让「生成今日调仓建议」可以从组合未覆盖的领域里选真实候选基金买入，同时用当日涨跌幅硬性拦住追高买入。

**Architecture:** 领域判定与两道闸门做成 `domain` 层纯函数；新领域探索抽成独立的 `application.SectorExplorer`，复用从 `IndustryFundService` 抽出的共享候选构建器；`RecommendationService` 只多一个可选依赖，nil 时行为与今天完全一致。

**Tech Stack:** Go 1.24.3（`~/sdk/go1.24.3/bin`）、Gin、SQLite、React + Vitest（node v20.20.0）

设计文档：`docs/superpowers/specs/2026-08-05-new-sector-exploration-and-chase-guard-design.md`

## Global Constraints

- 后端命令必须先 `export PATH=$HOME/sdk/go1.24.3/bin:$PATH`；前端必须先 `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH`。
- 单位：`MaxNewSectorWeight` 是 0-1 小数；`ChaseTrimPct` / `ChaseBlockPct` 是百分比数值（3.0 = 涨 3%）；`ChaseTrimRatio` 是 0-1 小数。
- 「未知」一律用 `*float64` 的 nil 或 map 里缺 key 表示，绝不用 0 代替。
- 所有新增 warning 用中文，句式跟现有 warning 一致（如「买入金额已按可用现金和卖出金额缩放」）。
- 每个 task 结束时 `go test ./...` 全绿才提交。

---

### Task 1: 领域覆盖判定

**Files:**
- Create: `backend/internal/domain/sector_coverage.go`
- Test: `backend/internal/domain/sector_coverage_test.go`

**Interfaces:**
- Consumes: `domain.Industries()`, `domain.Industry`, `domain.CurrentPosition`
- Produces:
  - `func IndustriesForName(name string) []Industry`
  - `func CoveredIndustries(positions []CurrentPosition) map[string]bool`
  - `func UncoveredIndustries(positions []CurrentPosition) []Industry`
  - `type SectorPickInput struct { CoveredLabels []string; Uncovered []Industry; MarketContext *MarketContext }`
  - `type SectorPickChoice struct { Key, Reason string }`
  - `type SectorPickDraft struct { Picks []SectorPickChoice; Warnings []string }`

- [ ] **Step 1: 写失败的测试**

```go
package domain

import "testing"

func TestIndustriesForNameMatchesEveryHitKeyword(t *testing.T) {
	keys := industryKeys(IndustriesForName("华夏中证新能源汽车ETF联接A"))
	if !contains(keys, "xinnengyuan") || !contains(keys, "qiche") {
		t.Fatalf("新能源汽车基金应同时命中新能源和汽车，实际 %v", keys)
	}
}

func TestIndustriesForNameIgnoresBroadBasedFunds(t *testing.T) {
	if got := IndustriesForName("易方达沪深300ETF联接A"); len(got) != 0 {
		t.Fatalf("宽基不应归入任何行业，实际 %v", industryKeys(got))
	}
	if got := IndustriesForName(""); len(got) != 0 {
		t.Fatalf("空名字不应命中行业，实际 %v", industryKeys(got))
	}
}

func TestCoveredIndustriesSkipsEmptyPositions(t *testing.T) {
	covered := CoveredIndustries([]CurrentPosition{
		{Code: "001", Name: "国泰CES半导体芯片ETF联接A", Amount: 100},
		{Code: "002", Name: "招商中证白酒指数A", Amount: 0}, // 已清仓，不算暴露
		{Code: "003", Name: "", Amount: 100},
	})
	if !covered["bandaoti"] {
		t.Fatal("半导体应被判为已覆盖")
	}
	if covered["baijiu"] {
		t.Fatal("金额为 0 的持仓不应算作已覆盖")
	}
}

func TestUncoveredIndustriesExcludesCoveredOnes(t *testing.T) {
	positions := []CurrentPosition{{Code: "001", Name: "国泰CES半导体芯片ETF联接A", Amount: 100}}
	keys := industryKeys(UncoveredIndustries(positions))
	if contains(keys, "bandaoti") {
		t.Fatal("已覆盖的半导体不应出现在未覆盖列表里")
	}
	if !contains(keys, "yiyao") {
		t.Fatal("未持有的医药应出现在未覆盖列表里")
	}
	if len(keys) != len(Industries())-1 {
		t.Fatalf("未覆盖数量应为总数减一，实际 %d", len(keys))
	}
}

func industryKeys(list []Industry) []string {
	out := make([]string, 0, len(list))
	for _, ind := range list {
		out = append(out, ind.Key)
	}
	return out
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/domain/ -run Industries -v`
Expected: FAIL，`undefined: IndustriesForName`

- [ ] **Step 3: 实现**

```go
package domain

import "strings"

// IndustriesForName infers which curated industries a fund name belongs to by
// substring-matching the registry's keywords. A fund can belong to several
// (「新能源汽车」 is both), and a broad-based index fund belongs to none — that
// is not a gap in the data, it is the honest answer: it carries no sector bet.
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
	for _, p := range positions {
		if p.Amount <= 0 {
			continue
		}
		for _, ind := range IndustriesForName(p.Name) {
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
// today. Keywords are json:"-" on Industry, so the model sees key + label only.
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
// answer meaning "nothing worth adding today" — the prompt says so explicitly.
type SectorPickDraft struct {
	Picks    []SectorPickChoice `json:"picks"`
	Warnings []string           `json:"warnings"`
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/domain/ -v -run 'Industries|Covered|Uncovered'`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add backend/internal/domain/sector_coverage.go backend/internal/domain/sector_coverage_test.go
git commit -m "feat(recommendation): infer which sectors a portfolio already covers from fund names"
```

---

### Task 2: 两道硬闸（探索仓上限 + 当日追高分档）

**Files:**
- Modify: `backend/internal/domain/recommendation.go`
- Test: `backend/internal/domain/recommendation_test.go`

**Interfaces:**
- Consumes: Task 1 无依赖
- Produces:
  - `RiskRules` 新增 `MaxNewSectorWeight, ChaseTrimPct, ChaseBlockPct, ChaseTrimRatio float64`
  - `RecommendationTarget` 新增 `IsNewSector bool`
  - `ComputeRecommendationActionsArgs` 新增 `TodayChangePct map[string]float64`

- [ ] **Step 1: 写失败的测试**（追加到 `recommendation_test.go`）

```go
func chaseRules() RiskRules {
	return RiskRules{
		MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 1,
		MinTradeAmount: 100, MaxNewSectorWeight: 0.10,
		ChaseTrimPct: 3, ChaseBlockPct: 5, ChaseTrimRatio: 0.5,
	}
}

func findAction(t *testing.T, actions []RecommendationAction, code string) RecommendationAction {
	t.Helper()
	for _, a := range actions {
		if a.Code == code {
			return a
		}
	}
	t.Fatalf("找不到 %s 的动作", code)
	return RecommendationAction{}
}

func TestChaseGuardBlocksBuyAboveBlockPct(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount: 10000,
		Targets:    []RecommendationTarget{{Code: "000001", TargetWeight: 0.2, Validated: true}},
		Rules:      chaseRules(),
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
		CashAmount: 10000,
		Targets:    []RecommendationTarget{{Code: "000001", TargetWeight: 0.2, Validated: true}},
		Rules:      chaseRules(),
		TodayChangePct: map[string]float64{"000001": 3.0}, // 正好等于警戒线
	})
	got := findAction(t, actions, "000001")
	if got.Type != RecommendationActionBuy || got.Amount != 1000 {
		t.Fatalf("2000 元买入应打对折为 1000，实际 %+v", got)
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
	for _, w := range warnings {
		if strings.Contains(w, "000001") && strings.Contains(w, "追高") {
			mentioned = true
		}
	}
	if !mentioned {
		t.Fatalf("未取到涨跌幅必须明说没做追高校验，实际 %v", warnings)
	}
}

func TestChaseGuardTurnsDustBuysIntoWatch(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount: 1500,
		Targets:    []RecommendationTarget{{Code: "000001", TargetWeight: 0.1, Validated: true}},
		Rules:      chaseRules(),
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
	for _, w := range warnings {
		if strings.Contains(w, "新领域") {
			capped = true
		}
	}
	if !capped {
		t.Fatalf("缩放必须出 warning，实际 %v", warnings)
	}
}
```

注意：测试文件需要 `strings` import。

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/domain/ -run 'Chase|NewSector'`
Expected: FAIL，`unknown field TodayChangePct`

- [ ] **Step 3: 实现**

在 `RiskRules` 加四个字段并更新 `RulesForRiskProfile`：

```go
type RiskRules struct {
	MinCashWeight          float64 `json:"min_cash_weight"`
	MaxAssetWeight         float64 `json:"max_asset_weight"`
	MaxDailyTurnoverWeight float64 `json:"max_daily_turnover_weight"`
	MinTradeAmount         float64 `json:"min_trade_amount"`
	// MaxNewSectorWeight caps the combined weight of targets in sectors the
	// portfolio has never held, as a 0-1 fraction. Exploration is worth doing;
	// betting the portfolio on a sector nobody has looked at before is not.
	MaxNewSectorWeight float64 `json:"max_new_sector_weight"`
	// ChaseTrimPct / ChaseBlockPct are today's gain, in percent (3 = +3%), at
	// which a buy gets halved and at which it stops being a buy at all.
	ChaseTrimPct  float64 `json:"chase_trim_pct"`
	ChaseBlockPct float64 `json:"chase_block_pct"`
	// ChaseTrimRatio is what a buy in the warning band is multiplied by.
	ChaseTrimRatio float64 `json:"chase_trim_ratio"`
}

func RulesForRiskProfile(profile RiskProfile) RiskRules {
	switch profile.Normalized() {
	case RiskProfileConservative:
		return RiskRules{MinCashWeight: 0.15, MaxAssetWeight: 0.20, MaxDailyTurnoverWeight: 0.15, MinTradeAmount: 100,
			MaxNewSectorWeight: 0.05, ChaseTrimPct: 2, ChaseBlockPct: 4, ChaseTrimRatio: 0.5}
	case RiskProfileAggressive:
		return RiskRules{MinCashWeight: 0.03, MaxAssetWeight: 0.40, MaxDailyTurnoverWeight: 0.40, MinTradeAmount: 100,
			MaxNewSectorWeight: 0.15, ChaseTrimPct: 4, ChaseBlockPct: 7, ChaseTrimRatio: 0.5}
	default:
		return RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100,
			MaxNewSectorWeight: 0.10, ChaseTrimPct: 3, ChaseBlockPct: 5, ChaseTrimRatio: 0.5}
	}
}
```

`RecommendationTarget` 加 `IsNewSector bool \`json:"is_new_sector"\``，`ComputeRecommendationActionsArgs` 加 `TodayChangePct map[string]float64`。

`normalizedTargets` 之后、生成动作之前插入探索仓上限（写成独立函数）：

```go
// capNewSectorWeight scales the combined weight of new-sector targets down to
// the risk profile's exploration budget. Everything else keeps its weight — an
// over-eager exploration must not shrink the positions that are already working.
func capNewSectorWeight(targets []RecommendationTarget, rules RiskRules) ([]RecommendationTarget, bool) {
	if rules.MaxNewSectorWeight <= 0 {
		return targets, false
	}
	var sum float64
	for _, t := range targets {
		if t.IsNewSector {
			sum += t.TargetWeight
		}
	}
	if sum <= rules.MaxNewSectorWeight || sum <= 0 {
		return targets, false
	}
	ratio := rules.MaxNewSectorWeight / sum
	for i := range targets {
		if targets[i].IsNewSector {
			targets[i].TargetWeight *= ratio
		}
	}
	return targets, true
}
```

在 `ComputeRecommendationActions` 里 `targets, warnings := normalizedTargets(...)` 后面接：

```go
	targets, cappedNewSector := capNewSectorWeight(targets, rules)
	if cappedNewSector {
		warnings = append(warnings, fmt.Sprintf("新领域标的合计仓位已按探索上限 %.0f%% 缩放", rules.MaxNewSectorWeight*100))
	}
```

在 `scaleTurnover` 之前插入追高闸门：

```go
// applyChaseGuard is the "don't buy what already ran today" rule. It runs
// before turnover and cash scaling so the blocked amounts never take part in
// those ratios — scale first and the surviving buys would depend on how much
// was about to be thrown away.
//
// A missing entry means the source reported no move for today, which is not
// the same as a flat day. Those buys go through untouched and say so: a silent
// pass would read as "checked and fine", which is exactly the illusion this
// guard exists to remove.
func applyChaseGuard(actions []RecommendationAction, todayChangePct map[string]float64, rules RiskRules) ([]RecommendationAction, []string) {
	warnings := []string{}
	if rules.ChaseBlockPct <= 0 && rules.ChaseTrimPct <= 0 {
		return actions, warnings
	}
	for i := range actions {
		action := &actions[i]
		if !action.Executable || action.Type != RecommendationActionBuy {
			continue
		}
		label := firstRecommendationName(action.Name, action.Code)
		pct, ok := todayChangePct[action.Code]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("未取到 %s（%s）当日涨跌幅，本次未对其做追高校验", label, action.Code))
			continue
		}
		if rules.ChaseBlockPct > 0 && pct >= rules.ChaseBlockPct {
			blockChaseBuy(action, fmt.Sprintf("当日已涨 %.2f%%，超过 %.1f%% 追高禁区，转为观察", pct, rules.ChaseBlockPct))
			warnings = append(warnings, fmt.Sprintf("%s 当日已涨 %.2f%%，超过追高禁区，买入转为观察", label, pct))
			continue
		}
		if rules.ChaseTrimPct <= 0 || pct < rules.ChaseTrimPct || rules.ChaseTrimRatio <= 0 {
			continue
		}
		trimmed := roundMoney(action.Amount * rules.ChaseTrimRatio)
		if trimmed < rules.MinTradeAmount {
			blockChaseBuy(action, fmt.Sprintf("当日已涨 %.2f%%，按 %.0f%% 缩减后不足最小交易额，转为观察", pct, rules.ChaseTrimRatio*100))
			warnings = append(warnings, fmt.Sprintf("%s 当日已涨 %.2f%%，缩减后低于最小交易额，买入转为观察", label, pct))
			continue
		}
		action.Amount = trimmed
		action.Warning = joinRecommendationWarnings(action.Warning,
			fmt.Sprintf("当日已涨 %.2f%%，买入金额按 %.0f%% 缩减", pct, rules.ChaseTrimRatio*100))
		warnings = append(warnings, fmt.Sprintf("%s 当日已涨 %.2f%%，买入金额已缩减", label, pct))
	}
	return actions, warnings
}

func blockChaseBuy(action *RecommendationAction, note string) {
	action.Type = RecommendationActionWatch
	action.Amount = 0
	action.Executable = false
	action.Warning = joinRecommendationWarnings(action.Warning, note)
}

func joinRecommendationWarnings(existing, added string) string {
	if existing == "" {
		return added
	}
	return existing + "；" + added
}
```

调用点（`ComputeRecommendationActions` 尾部）：

```go
	actions, chaseWarnings := applyChaseGuard(actions, args.TodayChangePct, rules)
	warnings = append(warnings, chaseWarnings...)
	actions, scaledTurnover := scaleTurnover(actions, total*rules.MaxDailyTurnoverWeight)
	...
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/domain/`
Expected: ok（含原有测试）

- [ ] **Step 5: 提交**

```bash
git add backend/internal/domain/recommendation.go backend/internal/domain/recommendation_test.go
git commit -m "feat(recommendation): halve or block buys that already ran today, and cap the exploration budget"
```

---

### Task 3: 抽出共享候选构建器

**Files:**
- Create: `backend/internal/application/industry_shortlist.go`
- Modify: `backend/internal/application/industry_fund_service.go`
- Test: `backend/internal/application/industry_shortlist_test.go`

**Interfaces:**
- Consumes: `IndustryCandidateSource`, `IndustryQuoteProvider`, `IndustryQuoteCache`（保持现有定义）
- Produces:
  - `type IndustryShortlistBuilder struct { Candidates IndustryCandidateSource; Quotes IndustryQuoteProvider; Cache IndustryQuoteCache; Now func() time.Time }`
  - `func (b IndustryShortlistBuilder) Shortlist(ctx context.Context, industry domain.Industry, token string, enrichLimit, keepLimit int) []domain.IndustryCurationCandidate`

- [ ] **Step 1: 写失败的测试**

```go
package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func TestShortlistTruncatesToKeepLimit(t *testing.T) {
	src := &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{
		"医药": {{Code: "000001"}, {Code: "000002"}, {Code: "000003"}},
	}}
	quotes := &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{
		"000001": {Code: "000001", Name: "A", Performance: &domain.FundPerformance{Return1Y: 30}},
		"000002": {Code: "000002", Name: "B", Performance: &domain.FundPerformance{Return1Y: 20}},
		"000003": {Code: "000003", Name: "C", Performance: &domain.FundPerformance{Return1Y: 10}},
	}}
	builder := IndustryShortlistBuilder{Candidates: src, Quotes: quotes}
	got := builder.Shortlist(context.Background(), domain.Industry{Key: "yiyao", Keywords: []string{"医药"}}, "", 3, 2)
	if len(got) != 2 {
		t.Fatalf("keepLimit=2 应只留 2 只，实际 %d", len(got))
	}
	if got[0].Code != "000001" {
		t.Fatalf("应按评分降序，实际第一名 %s", got[0].Code)
	}
}

func TestShortlistCarriesTodayChangePct(t *testing.T) {
	src := &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}}}
	quotes := &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{
		"000001": {Code: "000001", Name: "A", EstimateGrowth: "2.35"},
	}}
	got := IndustryShortlistBuilder{Candidates: src, Quotes: quotes}.
		Shortlist(context.Background(), domain.Industry{Key: "yiyao", Keywords: []string{"医药"}}, "", 5, 5)
	if len(got) != 1 || got[0].TodayChangePct == nil {
		t.Fatalf("候选应带上当日涨跌幅，实际 %+v", got)
	}
	if *got[0].TodayChangePct != 2.35 {
		t.Fatalf("当日涨跌幅应为 2.35，实际 %v", *got[0].TodayChangePct)
	}
}

func TestShortlistReturnsEmptyWhenSourceFails(t *testing.T) {
	got := IndustryShortlistBuilder{Candidates: &fakeCandidateSource{}, Quotes: &fakeIndustryQuotes{}}.
		Shortlist(context.Background(), domain.Industry{Key: "yiyao", Keywords: []string{"医药"}}, "", 5, 5)
	if len(got) != 0 {
		t.Fatalf("没有候选时应返回空，实际 %d", len(got))
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/application/ -run Shortlist`
Expected: FAIL，`undefined: IndustryShortlistBuilder`

- [ ] **Step 3: 实现**

把 `industry_fund_service.go` 里的 `collectCandidates`、`enrich`、`quoteWithCache`、`candidateFromQuote`、`entryNavFromQuote` 整体搬到 `industry_shortlist.go`，改挂在 `IndustryShortlistBuilder` 上，常量 `industryMaxCandidates` / `industryEnrichConcurrency` / `industryCacheFreshnessSec` 一并搬过去。新文件骨架：

```go
// IndustryShortlistBuilder turns an industry into a scored shortlist of real
// funds. Both the 基金发现 page and the 调仓建议 exploration path need exactly
// this, with different limits — one copy, two callers.
type IndustryShortlistBuilder struct {
	Candidates IndustryCandidateSource
	Quotes     IndustryQuoteProvider
	Cache      IndustryQuoteCache // optional
	Now        func() time.Time   // optional, defaults to time.Now().UTC
}

func (b IndustryShortlistBuilder) Shortlist(ctx context.Context, industry domain.Industry,
	tushareToken string, enrichLimit, keepLimit int) []domain.IndustryCurationCandidate {
	codes := b.collectCandidates(ctx, industry)
	if len(codes) == 0 {
		return nil
	}
	cands := b.enrich(ctx, codes[:min(len(codes), enrichLimit)], tushareToken)
	if len(cands) == 0 {
		return nil
	}
	scored := domain.ScoreCandidates(cands)
	if len(scored) > keepLimit {
		scored = scored[:keepLimit]
	}
	return scored
}

func (b IndustryShortlistBuilder) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now().UTC()
}
```

`candidateFromQuote` 里补当日涨跌幅：

```go
	if pct, ok := q.TodayChangePct(time.Now().UTC()); ok {
		c.TodayChangePct = &pct
	}
```

`IndustryFundService` 保留字段但改为持有 builder，`buildRun` 改成：

```go
	scored := s.shortlist.Shortlist(ctx, industry, aiConfig.TushareToken, industryEnrichLimit, industryShortlistLimit)
	if len(scored) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("该行业暂未找到候选基金或行情获取失败，请稍后重试")
	}
```

`NewIndustryFundService` 里构造 builder：

```go
	shortlist: IndustryShortlistBuilder{Candidates: args.Candidates, Quotes: args.Quotes, Cache: args.Cache, Now: now},
```

同时给 `domain.IndustryCurationCandidate` 加字段：

```go
	// TodayChangePct is today's move in percent. nil = the source reported no
	// move for today; 0 would read as "flat", which is a different claim.
	TodayChangePct *float64 `json:"today_change_pct,omitempty"`
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/application/ ./internal/domain/`
Expected: ok — 现有 `industry_fund_service_test.go` 全绿即证明重构无行为变化

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/industry_shortlist.go backend/internal/application/industry_shortlist_test.go backend/internal/application/industry_fund_service.go backend/internal/domain/industry_fund.go
git commit -m "refactor(industry): extract the shortlist builder so rebalancing can reuse it"
```

---

### Task 4: AI 选行业（infrastructure/ai）

**Files:**
- Create: `backend/internal/infrastructure/ai/sector_pick_structurer.go`
- Test: `backend/internal/infrastructure/ai/sector_pick_structurer_test.go`

**Interfaces:**
- Consumes: Task 1 的 `domain.SectorPickInput` / `domain.SectorPickDraft`、现有 `TextGenerator`、`extractJSONPayload`
- Produces:
  - `type SectorPickStructurer struct{...}`
  - `func NewSectorPickStructurer() SectorPickStructurer`
  - `func NewSectorPickStructurerWithGenerator(g TextGenerator) SectorPickStructurer`
  - `func (s SectorPickStructurer) PickSectors(ctx context.Context, in domain.SectorPickInput, config domain.AIConfig) (domain.SectorPickDraft, error)`

- [ ] **Step 1: 写失败的测试**

```go
package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestPickSectorsParsesDraft(t *testing.T) {
	gen := &stubGenerator{text: "```json\n{\"picks\":[{\"key\":\"yiyao\",\"reason\":\"资金回流\"}],\"warnings\":[]}\n```"}
	draft, err := NewSectorPickStructurerWithGenerator(gen).PickSectors(context.Background(), domain.SectorPickInput{
		Uncovered: []domain.Industry{{Key: "yiyao", Label: "医药医疗"}},
	}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("PickSectors: %v", err)
	}
	if len(draft.Picks) != 1 || draft.Picks[0].Key != "yiyao" {
		t.Fatalf("解析结果不对：%+v", draft)
	}
}

func TestPickSectorsPromptCarriesUncoveredAndAllowsEmpty(t *testing.T) {
	gen := &stubGenerator{text: `{"picks":[]}`}
	if _, err := NewSectorPickStructurerWithGenerator(gen).PickSectors(context.Background(), domain.SectorPickInput{
		CoveredLabels: []string{"半导体/芯片"},
		Uncovered:     []domain.Industry{{Key: "yiyao", Label: "医药医疗"}},
	}, domain.AIConfig{}); err != nil {
		t.Fatalf("空 picks 是合法答案：%v", err)
	}
	if !strings.Contains(gen.userPrompt, "yiyao") || !strings.Contains(gen.userPrompt, "半导体/芯片") {
		t.Fatalf("prompt 应包含未覆盖行业和已覆盖领域：%s", gen.userPrompt)
	}
	if !strings.Contains(gen.userPrompt, "空数组") {
		t.Fatal("prompt 必须明确允许返回空数组")
	}
}
```

若 `stubGenerator` 不存在或不记录 userPrompt，参照 `recommendation_structurer_test.go` 里已有的 fake（同包），必要时给它加一个 `userPrompt` 字段。

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/infrastructure/ai/ -run PickSectors`
Expected: FAIL，`undefined: NewSectorPickStructurerWithGenerator`

- [ ] **Step 3: 实现**

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

type SectorPickStructurer struct {
	generator TextGenerator
}

func NewSectorPickStructurer() SectorPickStructurer {
	return NewSectorPickStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewSectorPickStructurerWithGenerator(generator TextGenerator) SectorPickStructurer {
	return SectorPickStructurer{generator: generator}
}

func (s SectorPickStructurer) PickSectors(ctx context.Context, in domain.SectorPickInput, config domain.AIConfig) (domain.SectorPickDraft, error) {
	systemPrompt := `你是一位克制的资产配置助手，只判断"当下值不值得为一个组合新增某个行业方向"。
所有判断只能依据输入数据，绝不编造或引用输入之外的行情数字。只输出 JSON 对象，不输出 Markdown、解释或代码块。`
	payload, _ := json.MarshalIndent(in, "", "  ")
	userPrompt := `以下是某个投资组合已覆盖的领域、尚未覆盖的候选行业列表，以及当日板块资金流向（market_context，可能缺失）。请判断今天是否值得为该组合新增行业方向。
约束：
1. 输出字段为 picks 和 warnings；picks 每项字段为 key 和 reason；
2. key 必须来自 uncovered 列表中的 key，不得自造；
3. 最多选 2 个；没有值得新增的行业时必须返回空数组，不要为了凑数硬选；
4. reason 必须引用 market_context 的资金面证据或该行业的景气逻辑；market_context 缺失时不得编造资金流数字，只能给出逻辑层面的理由；
5. 不要输出基金代码、不要输出仓位，只选行业方向。

输入:
` + string(payload)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.SectorPickDraft{}, err
	}
	var draft domain.SectorPickDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &draft); err != nil {
		return domain.SectorPickDraft{}, fmt.Errorf("parse sector pick JSON: %w", err)
	}
	return draft, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/infrastructure/ai/`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/ai/sector_pick_structurer.go backend/internal/infrastructure/ai/sector_pick_structurer_test.go
git commit -m "feat(recommendation): ask the AI which uncovered sectors are worth exploring today"
```

---

### Task 5: SectorExplorer

**Files:**
- Create: `backend/internal/application/sector_exploration.go`
- Test: `backend/internal/application/sector_exploration_test.go`

**Interfaces:**
- Consumes: Task 1 的 `domain.UncoveredIndustries` / `SectorPickDraft`、Task 3 的 `IndustryShortlistBuilder`
- Produces:
  - `type SectorPickAI interface { PickSectors(ctx, domain.SectorPickInput, domain.AIConfig) (domain.SectorPickDraft, error) }`
  - `type SectorExplorer struct{ ... }` + `NewSectorExplorer(SectorExplorerArgs) *SectorExplorer`
  - `func (e *SectorExplorer) Explore(ctx, positions []domain.CurrentPosition, mc *domain.MarketContext, cfg domain.AIConfig) ([]domain.SectorCandidateGroup, []string)`
  - `domain.SectorCandidateGroup`（在 Task 6 的 domain 改动里定义，本 task 先建它）

- [ ] **Step 1: 写失败的测试**

```go
package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeSectorPickAI struct {
	draft domain.SectorPickDraft
	err   error
	calls int
	last  domain.SectorPickInput
}

func (f *fakeSectorPickAI) PickSectors(_ context.Context, in domain.SectorPickInput, _ domain.AIConfig) (domain.SectorPickDraft, error) {
	f.calls++
	f.last = in
	return f.draft, f.err
}

func explorerWith(ai *fakeSectorPickAI, quotes map[string]domain.AssetQuote, byKeyword map[string][]domain.FundMatchCandidate) *SectorExplorer {
	return NewSectorExplorer(SectorExplorerArgs{
		AI: ai,
		Shortlist: IndustryShortlistBuilder{
			Candidates: &fakeCandidateSource{byKeyword: byKeyword},
			Quotes:     &fakeIndustryQuotes{byCode: quotes},
		},
	})
}

func TestExploreSkipsAIWhenEverySectorIsCovered(t *testing.T) {
	positions := make([]domain.CurrentPosition, 0)
	for _, ind := range domain.Industries() {
		positions = append(positions, domain.CurrentPosition{Code: ind.Key, Name: ind.Keywords[0] + "基金", Amount: 100})
	}
	ai := &fakeSectorPickAI{}
	groups, warnings := explorerWith(ai, nil, nil).Explore(context.Background(), positions, nil, domain.AIConfig{})
	if ai.calls != 0 {
		t.Fatal("没有未覆盖行业时不应调用 AI")
	}
	if len(groups) != 0 || len(warnings) != 0 {
		t.Fatalf("应安静返回空，实际 groups=%d warnings=%v", len(groups), warnings)
	}
}

func TestExploreDegradesWhenAIFails(t *testing.T) {
	ai := &fakeSectorPickAI{err: errors.New("boom")}
	groups, warnings := explorerWith(ai, nil, nil).Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 0 {
		t.Fatal("AI 失败不应产出候选")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "未做新领域探索") {
		t.Fatalf("应降级并说明原因，实际 %v", warnings)
	}
}

func TestExploreDropsUnknownKeys(t *testing.T) {
	ai := &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{
		{Key: "buchunzai", Reason: "编的"},
		{Key: "yiyao", Reason: "资金回流"},
	}}}
	explorer := explorerWith(ai,
		map[string]domain.AssetQuote{"000001": {Code: "000001", Name: "医药基金"}},
		map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}})
	groups, warnings := explorer.Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 1 || groups[0].IndustryKey != "yiyao" {
		t.Fatalf("非法 key 应被丢弃，实际 %+v", groups)
	}
	if groups[0].PickReason != "资金回流" {
		t.Fatalf("应带上 AI 的选择理由，实际 %q", groups[0].PickReason)
	}
	var dropped bool
	for _, w := range warnings {
		if strings.Contains(w, "buchunzai") {
			dropped = true
		}
	}
	if !dropped {
		t.Fatalf("丢弃非法 key 要出 warning，实际 %v", warnings)
	}
}

func TestExploreCapsAtTwoSectors(t *testing.T) {
	ai := &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{
		{Key: "yiyao"}, {Key: "keji"}, {Key: "junkong"},
	}}}
	explorer := explorerWith(ai,
		map[string]domain.AssetQuote{"000001": {Code: "000001", Name: "基金"}},
		map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}, "科技": {{Code: "000001"}}, "军工": {{Code: "000001"}}})
	groups, _ := explorer.Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) > 2 {
		t.Fatalf("最多探索 2 个行业，实际 %d", len(groups))
	}
}

func TestExploreWarnsWhenSectorHasNoCandidates(t *testing.T) {
	ai := &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{{Key: "yiyao"}}}}
	groups, warnings := explorerWith(ai, nil, nil).Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 0 {
		t.Fatal("拿不到候选不应产出空组")
	}
	var warned bool
	for _, w := range warnings {
		if strings.Contains(w, "医药医疗") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("拿不到候选要出 warning，实际 %v", warnings)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/application/ -run Explore`
Expected: FAIL，`undefined: NewSectorExplorer`

- [ ] **Step 3: 实现**

```go
package application

import (
	"context"

	"market-backend/internal/domain"
)

const (
	// Two sectors is the whole exploration budget: each one costs a theme search
	// plus a batch of quote fetches, and the shortlists have to fit next to the
	// full portfolio in one prompt.
	sectorExploreMaxSectors = 2
	// Smaller than the 基金发现 page's 15/12 on purpose — this shortlist rides
	// along with a rebalance, it is not the main event.
	sectorExploreEnrichLimit = 8
	sectorExploreKeepLimit   = 5
)

type SectorPickAI interface {
	PickSectors(ctx context.Context, in domain.SectorPickInput, config domain.AIConfig) (domain.SectorPickDraft, error)
}

type SectorExplorerArgs struct {
	AI        SectorPickAI
	Shortlist IndustryShortlistBuilder
}

// SectorExplorer finds real, scored fund candidates in sectors a portfolio has
// no exposure to. Every step degrades to "no candidates plus a warning" rather
// than failing: a rebalance that cannot explore is still a rebalance.
type SectorExplorer struct {
	ai        SectorPickAI
	shortlist IndustryShortlistBuilder
}

func NewSectorExplorer(args SectorExplorerArgs) *SectorExplorer {
	return &SectorExplorer{ai: args.AI, shortlist: args.Shortlist}
}

func (e *SectorExplorer) Explore(ctx context.Context, positions []domain.CurrentPosition,
	marketContext *domain.MarketContext, config domain.AIConfig) ([]domain.SectorCandidateGroup, []string) {
	if e == nil || e.ai == nil {
		return nil, nil
	}
	uncovered := domain.UncoveredIndustries(positions)
	if len(uncovered) == 0 {
		return nil, nil
	}
	draft, err := e.ai.PickSectors(ctx, domain.SectorPickInput{
		CoveredLabels: coveredLabels(positions),
		Uncovered:     uncovered,
		MarketContext: marketContext,
	}, config)
	if err != nil {
		return nil, []string{"本次未做新领域探索：" + err.Error()}
	}
	warnings := append([]string{}, draft.Warnings...)
	allowed := map[string]domain.Industry{}
	for _, ind := range uncovered {
		allowed[ind.Key] = ind
	}
	groups := []domain.SectorCandidateGroup{}
	for _, pick := range draft.Picks {
		if len(groups) >= sectorExploreMaxSectors {
			break
		}
		industry, ok := allowed[pick.Key]
		if !ok {
			warnings = append(warnings, "AI 选择的行业 "+pick.Key+" 不在未覆盖列表中，已忽略")
			continue
		}
		delete(allowed, pick.Key) // 同一个行业被选两次时只探索一次
		cands := e.shortlist.Shortlist(ctx, industry, config.TushareToken, sectorExploreEnrichLimit, sectorExploreKeepLimit)
		if len(cands) == 0 {
			warnings = append(warnings, "未能为「"+industry.Label+"」找到可用候选基金，本次跳过该方向")
			continue
		}
		groups = append(groups, domain.SectorCandidateGroup{
			IndustryKey:   industry.Key,
			IndustryLabel: industry.Label,
			PickReason:    pick.Reason,
			Candidates:    cands,
		})
	}
	return groups, warnings
}

func coveredLabels(positions []domain.CurrentPosition) []string {
	covered := domain.CoveredIndustries(positions)
	labels := []string{}
	for _, ind := range domain.Industries() {
		if covered[ind.Key] {
			labels = append(labels, ind.Label)
		}
	}
	return labels
}
```

同时在 `domain/recommendation.go` 加：

```go
// SectorCandidateGroup is one uncovered industry the system pre-screened for
// this run, with real scored candidates. The AI may pick from these; it may not
// invent codes when the list is absent.
type SectorCandidateGroup struct {
	IndustryKey   string                      `json:"industry_key"`
	IndustryLabel string                      `json:"industry_label"`
	PickReason    string                      `json:"pick_reason"`
	Candidates    []IndustryCurationCandidate `json:"candidates"`
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/application/ ./internal/domain/`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/sector_exploration.go backend/internal/application/sector_exploration_test.go backend/internal/domain/recommendation.go
git commit -m "feat(recommendation): build real candidate shortlists for uncovered sectors"
```

---

### Task 6: 接线到调仓服务

**Files:**
- Modify: `backend/internal/application/recommendation_service.go`
- Modify: `backend/internal/domain/portfolio.go`（`AnalyzedHolding` 加字段）
- Modify: `backend/internal/domain/recommendation.go`（`RecommendationInput` 加字段）
- Modify: `backend/main.go`
- Test: `backend/internal/application/recommendation_service_test.go`

**Interfaces:**
- Consumes: Task 1/2/3/5 全部
- Produces: `RecommendationServiceArgs` 新增 `Explorer *SectorExplorer`（可选）

- [ ] **Step 1: 写失败的测试**（追加到 `recommendation_service_test.go`）

```go
func TestGenerateFeedsTodayChangeAndSectorCandidates(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	svc.quotes = fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "国泰CES半导体芯片ETF联接A", EstimateGrowth: "1.5"}}
	svc.explorer = NewSectorExplorer(SectorExplorerArgs{
		AI: &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{{Key: "yiyao", Reason: "资金回流"}}}},
		Shortlist: IndustryShortlistBuilder{
			Candidates: &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}}},
			Quotes:     &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{"000001": {Code: "000001", Name: "工银前沿医疗股票A", EstimateGrowth: "0.8"}}},
		},
	})
	if _, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(seen.Quotes) == 0 || seen.Quotes[0].TodayChangePct == nil || *seen.Quotes[0].TodayChangePct != 1.5 {
		t.Fatalf("持仓当日涨跌幅未进入 input：%+v", seen.Quotes)
	}
	if len(seen.NewSectorCandidates) != 1 || seen.NewSectorCandidates[0].IndustryKey != "yiyao" {
		t.Fatalf("新领域候选未进入 input：%+v", seen.NewSectorCandidates)
	}
}

func TestValidateTargetsMarksOnlyGenuinelyNewSectors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		targetName string
		want       bool
	}{
		{"未覆盖领域", "工银前沿医疗股票A", true},
		{"同领域换基金", "华夏国证半导体芯片ETF联接A", false},
		{"宽基不算新领域", "易方达沪深300ETF联接A", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRecommendationRepo()
			svc := newTestRecommendationService(repo, fakeRecommendationAI{
				draft: domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "000001", TargetWeight: 0.05, IsNew: true}}},
			})
			svc.quotes = fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "国泰CES半导体芯片ETF联接A"}}
			svc.validator = fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{Code: "000001", Name: tc.targetName}}
			id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			run := repo.store[id]
			if len(run.Targets) != 1 {
				t.Fatalf("应有 1 个目标，实际 %+v", run.Targets)
			}
			if run.Targets[0].IsNewSector != tc.want {
				t.Fatalf("IsNewSector 应为 %v，实际 %v", tc.want, run.Targets[0].IsNewSector)
			}
		})
	}
}

func TestGenerateWithoutExplorerBehavesAsBefore(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(seen.NewSectorCandidates) != 0 {
		t.Fatalf("没有 explorer 时不应有候选：%+v", seen.NewSectorCandidates)
	}
	if repo.store[id].Status != domain.RecommendationRunCompleted {
		t.Fatalf("运行应正常完成，实际 %+v", repo.store[id])
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/application/ -run Recommendation`
Expected: FAIL

- [ ] **Step 3: 实现**

`domain/portfolio.go` 的 `AnalyzedHolding` 加：

```go
	// TodayChangePct is today's move in percent. nil = the source reported no
	// move for today — the chase guard must be able to tell "flat" from "unknown".
	TodayChangePct *float64 `json:"today_change_pct,omitempty"`
```

`domain/recommendation.go` 的 `RecommendationInput` 加：

```go
	// NewSectorCandidates are pre-screened real funds in sectors the portfolio
	// does not hold. Empty means no exploration happened this run, and the
	// prompt forbids the model from inventing codes to fill the gap.
	NewSectorCandidates []SectorCandidateGroup `json:"new_sector_candidates,omitempty"`
```

`recommendation_service.go`：

1. `RecommendationServiceArgs` / struct 加 `explorer *SectorExplorer`。
2. `buildRecommendation` 里，构造 quotes 时记录当日涨跌幅：

```go
	todayChange := map[string]float64{}
	...
		analyzed := domain.AnalyzedHolding{Code: holding.Code, Amount: holding.Amount, Quote: quote}
		if pct, ok := quote.TodayChangePct(s.now()); ok {
			analyzed.TodayChangePct = &pct
			todayChange[domain.NormalizeCode(holding.Code)] = pct
		}
		quotes = append(quotes, analyzed)
```

3. 资金面之后跑探索：

```go
	groups, exploreWarnings := s.explorer.Explore(ctx, positions, marketContext, aiConfig)
	for _, g := range groups {
		for _, c := range g.Candidates {
			if c.TodayChangePct != nil {
				todayChange[domain.NormalizeCode(c.Code)] = *c.TodayChangePct
			}
		}
	}
```

（`Explore` 的 receiver 已做 nil 检查，`s.explorer` 为 nil 时安全返回。）

4. `input` 带上 `NewSectorCandidates: groups`。
5. `validateTargets` 签名加 `covered map[string]bool`，在标记 `target.Validated = true` 之后、`IsNew` 分支里判定：

```go
		if target.IsNew {
			target.IsNewSector = isNewSectorTarget(target.Name, covered)
			if warn := chaseHighWarning(quote); warn != "" {
				warnings = append(warnings, warn)
			}
		}
```

```go
// isNewSectorTarget reports whether a name belongs only to sectors the
// portfolio has no exposure to. A name that matches no sector at all (a broad
// index, a bond fund) is not new-sector: it opens no new exposure to cap.
func isNewSectorTarget(name string, covered map[string]bool) bool {
	inds := domain.IndustriesForName(name)
	if len(inds) == 0 {
		return false
	}
	for _, ind := range inds {
		if covered[ind.Key] {
			return false
		}
	}
	return true
}
```

注意名字优先取校验器返回的 `quote.Name`：把现有 `if target.Name == "" { target.Name = quote.Name }` 保持在判定之前即可。

6. `ComputeRecommendationActions` 调用处传 `TodayChangePct: todayChange`，warnings 拼上 `exploreWarnings`。
7. `main.go`：

```go
	sectorExplorer := application.NewSectorExplorer(application.SectorExplorerArgs{
		AI: ai.NewSectorPickStructurer(),
		Shortlist: application.IndustryShortlistBuilder{
			Candidates: marketdata.NewFundSearcher(0),
			Quotes:     marketProvider,
			Cache:      marketCacheRepo,
		},
	})
```
并把 `Explorer: sectorExplorer` 传进 `NewRecommendationService`。

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go build ./... && go test ./...`
Expected: ok（`ai` 包的 ACP 测试环境性 flaky，重跑确认）

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/recommendation_service.go backend/internal/application/recommendation_service_test.go backend/internal/domain/portfolio.go backend/internal/domain/recommendation.go backend/main.go
git commit -m "feat(recommendation): wire sector exploration and today's move into the run"
```

---

### Task 7: 调仓 prompt

**Files:**
- Modify: `backend/internal/infrastructure/ai/recommendation_structurer.go`
- Test: `backend/internal/infrastructure/ai/recommendation_structurer_test.go`

- [ ] **Step 1: 写失败的测试**

```go
func TestRecommendationPromptExplainsNewSectorAndTodayChange(t *testing.T) {
	gen := &stubGenerator{text: `{"targets":[],"report":"","warnings":[]}`}
	pct := 2.5
	_, err := NewRecommendationStructurerWithGenerator(gen).RecommendTargets(context.Background(), domain.RecommendationInput{
		Quotes: []domain.AnalyzedHolding{{Code: "000001", TodayChangePct: &pct}},
		NewSectorCandidates: []domain.SectorCandidateGroup{{
			IndustryKey: "yiyao", IndustryLabel: "医药医疗",
			Candidates: []domain.IndustryCurationCandidate{{Code: "000002", Name: "医药基金"}},
		}},
	}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	for _, want := range []string{"new_sector_candidates", "today_change_pct", "max_new_sector_weight", "chase_block_pct"} {
		if !strings.Contains(gen.userPrompt, want) {
			t.Fatalf("prompt 缺少 %s", want)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/infrastructure/ai/ -run PromptExplains`
Expected: FAIL

- [ ] **Step 3: 实现** — 改 `buildRecommendationUserPrompt`：约束 6 改为「位置判断必须同时引用 `today_change_pct`（当日位置，缺失表示未取到，需注明）和 `return_1m`/`return_3m`（中期位置）」；新增三条：

```
12. new_sector_candidates 是系统为「组合当前完全没有暴露的领域」预先筛出的真实候选基金（含区间收益、同类排名、规模、回撤与当日涨跌幅）。你**可以但不必**从中选 1-2 只作为新增标的；这些标的的 target_weight 合计不得超过 rules.max_new_sector_weight；若候选都处在高位，宁可不选并在 report 中说明；
13. new_sector_candidates 缺失或为空时，不得提出输入中不存在的代码；
14. 当日涨幅已达到或超过 rules.chase_block_pct 的标的，不得给出高于其当前权重的目标仓位（系统也会拦截，但你的 report 必须与动作一致）。
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go test ./internal/infrastructure/ai/`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/ai/recommendation_structurer.go backend/internal/infrastructure/ai/recommendation_structurer_test.go
git commit -m "feat(recommendation): tell the model about the new-sector shortlist and today's move"
```

---

### Task 8: 前端「新领域」标签

**Files:**
- Modify: `frontend/src/lib/recommendation-api.ts`
- Modify: `frontend/src/components/RecommendationTab.tsx`
- Test: `frontend/src/components/RecommendationTab.test.tsx`

- [ ] **Step 1: 写失败的测试**

在 `RecommendationTab.test.tsx` 顶部 import 里加 `getRecommendationRun`，然后新增：

```tsx
it('tags a holding that opens a sector the portfolio never had', async () => {
  vi.mocked(getRecommendationRun).mockResolvedValueOnce({
    id: 'r1',
    portfolio_id: 'p1',
    status: 'completed',
    risk_profile: 'balanced',
    cash_amount: 200,
    total_asset_amount: 1200,
    actions: [
      { type: 'buy', code: '000001', name: '工银前沿医疗股票A', amount: 100, current_weight: 0, target_weight: 0.08, reason: '新增医药暴露', executable: true },
    ],
    targets: [
      { code: '000001', name: '工银前沿医疗股票A', target_weight: 0.08, reason: '新增医药暴露', risk_note: '', is_new: true, is_new_sector: true, validated: true },
    ],
    report: '',
    warnings: [],
    created_at: '2026-08-05T08:00:00Z',
    error_message: '',
  } as never)
  renderTab()
  expect(await screen.findByText('新领域')).toBeInTheDocument()
})
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && cd frontend && npx vitest run src/components/RecommendationTab.test.tsx`
Expected: FAIL

- [ ] **Step 3: 实现**

`recommendation-api.ts` 的 `RecommendationTarget` 加 `is_new_sector: boolean`。

`RecommendationTab.tsx` 的 `ActionGroup` 里，`const riskNote = ...` 旁边加 `const isNewSector = targets.get(action.code)?.is_new_sector`，标的名后渲染：

```tsx
{isNewSector ? (
  <span className="ml-1 rounded bg-primary/10 px-1 py-0.5 text-[10px] text-primary">新领域</span>
) : null}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && cd frontend && npm run test && npm run lint && npm run build`
Expected: 全绿

- [ ] **Step 5: 提交**

```bash
git add frontend/src/lib/recommendation-api.ts frontend/src/components/RecommendationTab.tsx frontend/src/components/RecommendationTab.test.tsx
git commit -m "feat(ui): tag the holdings a rebalance adds in a brand-new sector"
```

---

### Task 9: README + 全量验证

**Files:**
- Modify: `README.md`

- [ ] **Step 1: 更新 README 功能列表**

在「功能」一节补一条：

```
- 调仓建议会**主动探索组合尚未覆盖的领域**（候选基金来自真实的行业检索与打分，不是 AI 凭记忆报代码），并按风险档位限制探索仓位；**当日涨幅过高的买入会被自动减半或转为观察**，避免闭眼追高。
```

- [ ] **Step 2: 后端全量测试**

Run: `export PATH=$HOME/sdk/go1.24.3/bin:$PATH && cd backend && go vet ./... && go test ./...`
Expected: 全部 ok

- [ ] **Step 3: 前端全量验证**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && cd frontend && npm run test && npm run lint && npm run build`
Expected: 全绿

- [ ] **Step 4: 提交**

```bash
git add README.md
git commit -m "docs(readme): note the sector exploration and the chase guard"
```
