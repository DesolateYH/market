# Portfolio Recommendations Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build daily portfolio rebalancing recommendations that produce target weights and executable buy/sell amounts, support manual and scheduled generation, and allow marking a recommendation as executed to update local portfolio amounts and cash.

**Architecture:** Add a separate Recommendation/Rebalance domain beside the existing portfolio analysis domain. AI produces structured target weights; deterministic backend rules validate fund/ETF targets, enforce risk-profile constraints, compute buy/sell amounts, persist recommendation runs, and update the local amount-based portfolio ledger on execution.

**Tech Stack:** Go 1.x, Gin, sqlx, SQLite migrations, existing OpenAI/ACP text generator abstraction, existing marketdata provider, React 19, TypeScript, TanStack Query, Vitest, Tailwind/shadcn-style local UI primitives.

---

## File Structure

Backend domain:

- Modify `backend/internal/domain/portfolio.go`: extend `Holding`, add normalization helpers for optional amount fields.
- Modify `backend/internal/domain/portfolio_entity.go`: extend `Portfolio` with `cash_amount` and `risk_profile`.
- Create `backend/internal/domain/recommendation.go`: risk profiles, rules, recommendation entities, AI draft/input types, action computation.
- Modify `backend/internal/domain/schedule.go`: add `generate_recommendation` job kind and payload.

Backend persistence and services:

- Create `backend/internal/infrastructure/db/migrations/006_recommendations.sql`: portfolio extensions and recommendation tables.
- Modify `backend/internal/infrastructure/repository/portfolio_repo.go`: persist cash, risk profile, and holding display fields.
- Create `backend/internal/infrastructure/repository/recommendation_repo.go`: persist recommendation runs, targets, actions, and execute runs atomically with portfolio updates.
- Create `backend/internal/application/recommendation_service.go`: generate, list, get, execute recommendations.
- Create `backend/internal/infrastructure/ai/recommendation_structurer.go`: strict JSON target-weight generation through the existing `GenerateText` abstraction.
- Create `backend/internal/infrastructure/marketdata/fund_validator.go`: validate fund/ETF targets through the existing quote provider.

Backend HTTP/wiring:

- Create `backend/internal/interfaces/http/handlers_recommendation.go`: recommendation endpoints.
- Modify `backend/internal/interfaces/http/router.go`: add handler dependency and routes.
- Modify `backend/main.go`: construct recommendation dependencies and register scheduler handler.

Frontend:

- Modify `frontend/src/lib/portfolio-api.ts`: extended portfolio and holding types.
- Create `frontend/src/lib/recommendation-api.ts`: recommendation client and types.
- Modify `frontend/src/lib/schedule-api.ts`: add `generate_recommendation`.
- Modify `frontend/src/pages/PortfolioFormPage.tsx`: cash, risk profile, holding display fields.
- Modify `frontend/src/pages/PortfolioDetailPage.tsx`: add recommendation tab.
- Create `frontend/src/components/RecommendationTab.tsx`: recommendation UI and execute action.
- Modify `frontend/src/pages/ScheduleFormPage.tsx`: schedule recommendation jobs.

Tests:

- Create/modify matching `*_test.go` backend tests for every backend unit.
- Create/modify matching `.test.ts` / `.test.tsx` frontend tests for API, form, detail tab, and schedule form.

Keep commits task-scoped and stage explicit paths only. The current worktree may contain unrelated uncommitted changes.

---

### Task 1: Domain Recommendation Model And Pure Rebalancing Logic

**Files:**
- Create: `backend/internal/domain/recommendation.go`
- Create: `backend/internal/domain/recommendation_test.go`
- Modify: `backend/internal/domain/portfolio.go`
- Modify: `backend/internal/domain/portfolio_entity.go`
- Modify: `backend/internal/domain/schedule.go`
- Modify: `backend/internal/domain/schedule_test.go`

- [ ] **Step 1: Write failing domain tests**

Create `backend/internal/domain/recommendation_test.go`:

```go
package domain

import "testing"

func TestRiskProfileRules(t *testing.T) {
	tests := []struct {
		profile RiskProfile
		minCash float64
		maxOne  float64
		maxTurn float64
	}{
		{RiskProfileConservative, 0.15, 0.20, 0.15},
		{RiskProfileBalanced, 0.08, 0.30, 0.25},
		{RiskProfileAggressive, 0.03, 0.40, 0.40},
		{"", 0.08, 0.30, 0.25},
	}
	for _, tt := range tests {
		rules := RulesForRiskProfile(tt.profile)
		if rules.MinCashWeight != tt.minCash || rules.MaxAssetWeight != tt.maxOne || rules.MaxDailyTurnoverWeight != tt.maxTurn {
			t.Fatalf("unexpected rules for %q: %+v", tt.profile, rules)
		}
		if rules.MinTradeAmount != 100 {
			t.Fatalf("expected default min trade amount 100, got %v", rules.MinTradeAmount)
		}
	}
}

func TestComputeRecommendationActionsAppliesCashAndTurnoverRules(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions: []CurrentPosition{
			{Code: "110011", Name: "Fund A", Amount: 600},
			{Code: "161725", Name: "Fund B", Amount: 400},
		},
		CashAmount: 200,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.30, Reason: "lower concentration", Validated: true},
			{Code: "510300", Name: "ETF C", TargetWeight: 0.30, Reason: "broad market", IsNew: true, Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100},
	})
	if len(warnings) == 0 {
		t.Fatal("expected warning when turnover is scaled")
	}
	var buyAmount, sellAmount float64
	for _, action := range actions {
		switch action.Type {
		case RecommendationActionBuy:
			buyAmount += action.Amount
		case RecommendationActionSell:
			sellAmount += action.Amount
		}
	}
	if buyAmount <= 0 || sellAmount <= 0 {
		t.Fatalf("expected both buy and sell actions, got %+v", actions)
	}
	if buyAmount+sellAmount > 300.0001 {
		t.Fatalf("turnover should be capped to 25%% of 1200, got buy+sell=%v", buyAmount+sellAmount)
	}
}

func TestComputeRecommendationActionsConvertsInvalidTargetsToWatch(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:  []CurrentPosition{{Code: "110011", Name: "Fund A", Amount: 1000}},
		CashAmount: 100,
		Targets: []RecommendationTarget{
			{Code: "BAD", Name: "Bad Fund", TargetWeight: 0.20, Reason: "ai suggested", Validated: false, Warning: "quote unavailable"},
		},
		Rules: RulesForRiskProfile(RiskProfileBalanced),
	})
	if len(warnings) == 0 {
		t.Fatal("expected warning for invalid target")
	}
	if len(actions) != 2 {
		t.Fatalf("expected watch plus sell action for current position, got %+v", actions)
	}
	if actions[0].Type != RecommendationActionWatch || actions[0].Executable {
		t.Fatalf("invalid target should become non-executable watch, got %+v", actions[0])
	}
}
```

Modify `backend/internal/domain/schedule_test.go` so `TestJobKindValid` also asserts:

```go
	if !JobKindGenerateRecommendation.Valid() {
		t.Fatal("generate_recommendation should be valid")
	}
```

- [ ] **Step 2: Run domain tests and confirm they fail**

Run:

```bash
cd backend
go test ./internal/domain
```

Expected: compile failure for undefined `RiskProfile`, `RulesForRiskProfile`, `ComputeRecommendationActions`, and `JobKindGenerateRecommendation`.

- [ ] **Step 3: Extend holding and portfolio domain models**

Modify `backend/internal/domain/portfolio.go`:

```go
import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)
```

Replace `Holding` with:

```go
type Holding struct {
	Code          string  `json:"code"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}
```

Replace `NewHolding` with:

```go
func NewHolding(code string, amount float64) (Holding, error) {
	return NormalizeHolding(Holding{Code: code, Amount: amount})
}

func NormalizeHolding(holding Holding) (Holding, error) {
	normalizedCode := NormalizeCode(holding.Code)
	if normalizedCode == "" {
		return Holding{}, fmt.Errorf("%w: code is required", ErrInvalidHolding)
	}
	if holding.Amount <= 0 || !isFiniteAmount(holding.Amount) {
		return Holding{}, fmt.Errorf("%w: amount must be greater than 0", ErrInvalidHolding)
	}
	if holding.CostAmount < 0 || !isFiniteAmount(holding.CostAmount) {
		return Holding{}, fmt.Errorf("%w: cost_amount must be non-negative", ErrInvalidHolding)
	}
	if !isFiniteAmount(holding.YesterdayGain) {
		return Holding{}, fmt.Errorf("%w: yesterday_gain must be finite", ErrInvalidHolding)
	}
	if !isFiniteAmount(holding.HoldingGain) {
		return Holding{}, fmt.Errorf("%w: holding_gain must be finite", ErrInvalidHolding)
	}
	holding.Code = normalizedCode
	return holding, nil
}

func isFiniteAmount(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
```

Modify `backend/internal/domain/portfolio_entity.go` by adding fields to `Portfolio`:

```go
	CashAmount  float64     `json:"cash_amount"`
	RiskProfile RiskProfile `json:"risk_profile"`
```

- [ ] **Step 4: Add recommendation domain code**

Create `backend/internal/domain/recommendation.go`:

```go
package domain

import (
	"fmt"
	"math"
)

var ErrInvalidRecommendation = fmt.Errorf("invalid recommendation")

type RiskProfile string

const (
	RiskProfileConservative RiskProfile = "conservative"
	RiskProfileBalanced     RiskProfile = "balanced"
	RiskProfileAggressive   RiskProfile = "aggressive"
)

func (p RiskProfile) Normalized() RiskProfile {
	if p == "" {
		return RiskProfileBalanced
	}
	return p
}

func (p RiskProfile) Valid() bool {
	switch p.Normalized() {
	case RiskProfileConservative, RiskProfileBalanced, RiskProfileAggressive:
		return true
	default:
		return false
	}
}

type RiskRules struct {
	MinCashWeight         float64
	MaxAssetWeight        float64
	MaxDailyTurnoverWeight float64
	MinTradeAmount        float64
}

func RulesForRiskProfile(profile RiskProfile) RiskRules {
	switch profile.Normalized() {
	case RiskProfileConservative:
		return RiskRules{MinCashWeight: 0.15, MaxAssetWeight: 0.20, MaxDailyTurnoverWeight: 0.15, MinTradeAmount: 100}
	case RiskProfileAggressive:
		return RiskRules{MinCashWeight: 0.03, MaxAssetWeight: 0.40, MaxDailyTurnoverWeight: 0.40, MinTradeAmount: 100}
	default:
		return RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100}
	}
}

type RecommendationRunStatus string

const (
	RecommendationRunRunning   RecommendationRunStatus = "running"
	RecommendationRunCompleted RecommendationRunStatus = "completed"
	RecommendationRunFailed    RecommendationRunStatus = "failed"
	RecommendationRunExecuted  RecommendationRunStatus = "executed"
)

type RecommendationActionType string

const (
	RecommendationActionBuy   RecommendationActionType = "buy"
	RecommendationActionSell  RecommendationActionType = "sell"
	RecommendationActionHold  RecommendationActionType = "hold"
	RecommendationActionWatch RecommendationActionType = "watch"
)

type RecommendationRun struct {
	ID               string                  `json:"id"`
	PortfolioID      string                  `json:"portfolio_id"`
	TriggeredBy      TriggeredBy             `json:"triggered_by"`
	Status           RecommendationRunStatus `json:"status"`
	RiskProfile      RiskProfile             `json:"risk_profile"`
	CashAmount       float64                 `json:"cash_amount"`
	TotalAssetAmount float64                 `json:"total_asset_amount"`
	Targets          []RecommendationTarget  `json:"targets"`
	Actions          []RecommendationAction  `json:"actions"`
	Report           string                  `json:"report"`
	Warnings         []string                `json:"warnings"`
	CreatedAt        time.Time               `json:"created_at"`
	CompletedAt      *time.Time              `json:"completed_at,omitempty"`
	ExecutedAt       *time.Time              `json:"executed_at,omitempty"`
	ErrorMessage     string                  `json:"error_message"`
}
```

Add `time` to the import list in the same file:

```go
import (
	"fmt"
	"math"
	"time"
)
```

Append the remaining domain types and pure calculation:

```go
type RecommendationTarget struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	TargetWeight float64 `json:"target_weight"`
	Reason       string  `json:"reason"`
	RiskNote     string  `json:"risk_note"`
	IsNew        bool    `json:"is_new"`
	Validated    bool    `json:"validated"`
	Warning      string  `json:"warning,omitempty"`
}

type RecommendationAction struct {
	Type          RecommendationActionType `json:"type"`
	Code          string                   `json:"code"`
	Name          string                   `json:"name"`
	Amount        float64                  `json:"amount"`
	CurrentWeight float64                  `json:"current_weight"`
	TargetWeight  float64                  `json:"target_weight"`
	Reason        string                   `json:"reason"`
	Executable    bool                     `json:"executable"`
	Warning       string                   `json:"warning,omitempty"`
}

type RecommendationInput struct {
	Portfolio Portfolio          `json:"portfolio"`
	Quotes    []AnalyzedHolding  `json:"quotes"`
	Rules     RiskRules          `json:"rules"`
	Sources   []SourceResult     `json:"sources"`
}

type RecommendationDraft struct {
	Targets  []RecommendationTarget `json:"targets"`
	Report   string                 `json:"report"`
	Warnings []string               `json:"warnings"`
}

type CurrentPosition struct {
	Code   string
	Name   string
	Amount float64
}

type ComputeRecommendationActionsArgs struct {
	Positions  []CurrentPosition
	Targets    []RecommendationTarget
	CashAmount float64
	Rules      RiskRules
}

func ComputeRecommendationActions(args ComputeRecommendationActionsArgs) ([]RecommendationAction, []string) {
	total := args.CashAmount
	current := map[string]CurrentPosition{}
	order := []string{}
	for _, position := range args.Positions {
		code := NormalizeCode(position.Code)
		if code == "" || position.Amount <= 0 {
			continue
		}
		position.Code = code
		current[code] = position
		order = append(order, code)
		total += position.Amount
	}
	if total <= 0 {
		return []RecommendationAction{}, []string{"组合总资产必须大于 0"}
	}

	rules := args.Rules
	if rules.MinTradeAmount <= 0 {
		rules.MinTradeAmount = 100
	}
	targets, warnings := normalizedTargets(args.Targets, rules)

	actions := make([]RecommendationAction, 0, len(targets)+len(current))
	targeted := map[string]struct{}{}
	for _, target := range targets {
		code := NormalizeCode(target.Code)
		if code == "" {
			continue
		}
		if !target.Validated {
			actions = append(actions, RecommendationAction{
				Type: RecommendationActionWatch, Code: code, Name: target.Name, TargetWeight: target.TargetWeight,
				Reason: target.Reason, Executable: false, Warning: target.Warning,
			})
			warnings = append(warnings, fmt.Sprintf("%s 未通过校验，转为观察项", code))
			continue
		}
		targeted[code] = struct{}{}
		position := current[code]
		actions = append(actions, actionForDelta(position, target, total, rules))
	}
	for _, code := range order {
		if _, ok := targeted[code]; ok {
			continue
		}
		position := current[code]
		target := RecommendationTarget{Code: code, Name: position.Name, TargetWeight: 0, Reason: "不在目标仓位中", Validated: true}
		actions = append(actions, actionForDelta(position, target, total, rules))
	}

	actions, scaledTurnover := scaleTurnover(actions, total*rules.MaxDailyTurnoverWeight)
	if scaledTurnover {
		warnings = append(warnings, "买卖金额已按单日最大调仓比例缩放")
	}
	actions, scaledCash := scaleBuysToCash(actions, args.CashAmount)
	if scaledCash {
		warnings = append(warnings, "买入金额已按可用现金和卖出金额缩放")
	}
	return actions, warnings
}

func normalizedTargets(targets []RecommendationTarget, rules RiskRules) ([]RecommendationTarget, []string) {
	out := make([]RecommendationTarget, 0, len(targets))
	warnings := []string{}
	maxInvestWeight := math.Max(0, 1-rules.MinCashWeight)
	var sum float64
	for _, target := range targets {
		target.Code = NormalizeCode(target.Code)
		if target.TargetWeight < 0 {
			target.TargetWeight = 0
		}
		if target.TargetWeight > rules.MaxAssetWeight {
			target.TargetWeight = rules.MaxAssetWeight
			warnings = append(warnings, fmt.Sprintf("%s 目标仓位已按单标的上限截断", target.Code))
		}
		sum += target.TargetWeight
		out = append(out, target)
	}
	if sum > maxInvestWeight && sum > 0 {
		ratio := maxInvestWeight / sum
		for i := range out {
			out[i].TargetWeight *= ratio
		}
		warnings = append(warnings, "目标仓位合计已按最低现金比例缩放")
	}
	return out, warnings
}

func actionForDelta(position CurrentPosition, target RecommendationTarget, total float64, rules RiskRules) RecommendationAction {
	currentWeight := 0.0
	if total > 0 {
		currentWeight = position.Amount / total
	}
	targetAmount := total * target.TargetWeight
	delta := targetAmount - position.Amount
	action := RecommendationAction{
		Type: RecommendationActionHold, Code: target.Code, Name: firstRecommendationName(target.Name, position.Name, target.Code),
		CurrentWeight: currentWeight, TargetWeight: target.TargetWeight, Reason: target.Reason, Executable: false,
	}
	if math.Abs(delta) < rules.MinTradeAmount {
		return action
	}
	if delta > 0 {
		action.Type = RecommendationActionBuy
		action.Amount = roundMoney(delta)
		action.Executable = true
		return action
	}
	action.Type = RecommendationActionSell
	action.Amount = roundMoney(math.Min(-delta, position.Amount))
	action.Executable = true
	return action
}

func scaleTurnover(actions []RecommendationAction, maxTurnover float64) ([]RecommendationAction, bool) {
	if maxTurnover <= 0 {
		return actions, false
	}
	var turnover float64
	for _, action := range actions {
		if action.Executable && (action.Type == RecommendationActionBuy || action.Type == RecommendationActionSell) {
			turnover += action.Amount
		}
	}
	if turnover <= maxTurnover || turnover == 0 {
		return actions, false
	}
	ratio := maxTurnover / turnover
	for i := range actions {
		if actions[i].Executable && (actions[i].Type == RecommendationActionBuy || actions[i].Type == RecommendationActionSell) {
			actions[i].Amount = roundMoney(actions[i].Amount * ratio)
		}
	}
	return actions, true
}

func scaleBuysToCash(actions []RecommendationAction, cashAmount float64) ([]RecommendationAction, bool) {
	var buys float64
	var sells float64
	for _, action := range actions {
		if !action.Executable {
			continue
		}
		if action.Type == RecommendationActionBuy {
			buys += action.Amount
		}
		if action.Type == RecommendationActionSell {
			sells += action.Amount
		}
	}
	available := cashAmount + sells
	if buys <= available || buys == 0 {
		return actions, false
	}
	ratio := available / buys
	for i := range actions {
		if actions[i].Executable && actions[i].Type == RecommendationActionBuy {
			actions[i].Amount = roundMoney(actions[i].Amount * ratio)
		}
	}
	return actions, true
}

func roundMoney(value float64) float64 {
	return math.Round(value*100) / 100
}

func firstRecommendationName(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
```

- [ ] **Step 5: Add schedule domain constants**

Modify `backend/internal/domain/schedule.go`:

```go
const (
	JobKindRunPortfolioAnalysis  JobKind = "run_portfolio_analysis"
	JobKindEvaluateAlerts        JobKind = "evaluate_alerts"
	JobKindGenerateReport        JobKind = "generate_report"
	JobKindGenerateRecommendation JobKind = "generate_recommendation"
)
```

Update `Valid`:

```go
func (k JobKind) Valid() bool {
	switch k {
	case JobKindRunPortfolioAnalysis, JobKindEvaluateAlerts, JobKindGenerateReport, JobKindGenerateRecommendation:
		return true
	}
	return false
}
```

Append payload type:

```go
// GenerateRecommendationPayload is the payload for JobKindGenerateRecommendation.
type GenerateRecommendationPayload struct {
	PortfolioID string `json:"portfolio_id"`
}
```

- [ ] **Step 6: Run domain tests and commit**

Run:

```bash
cd backend
gofmt -w internal/domain/portfolio.go internal/domain/portfolio_entity.go internal/domain/recommendation.go internal/domain/recommendation_test.go internal/domain/schedule.go internal/domain/schedule_test.go
go test ./internal/domain
```

Expected: PASS.

Commit:

```bash
git add backend/internal/domain/portfolio.go backend/internal/domain/portfolio_entity.go backend/internal/domain/recommendation.go backend/internal/domain/recommendation_test.go backend/internal/domain/schedule.go backend/internal/domain/schedule_test.go
git commit -m "feat: add recommendation domain model"
```

---

### Task 2: Portfolio Cash, Risk Profile, And Holding Display Fields

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/006_recommendations.sql`
- Modify: `backend/internal/infrastructure/db/migrator_test.go`
- Modify: `backend/internal/infrastructure/repository/portfolio_repo.go`
- Modify: `backend/internal/infrastructure/repository/portfolio_repo_test.go`
- Modify: `backend/internal/application/portfolio_management_service.go`
- Modify: `backend/internal/application/portfolio_management_service_test.go`
- Modify: `backend/internal/interfaces/http/handlers_portfolio.go`
- Modify: `backend/internal/interfaces/http/handlers_portfolio_test.go`

- [ ] **Step 1: Write failing migration and repository tests**

Modify `backend/internal/infrastructure/db/migrator_test.go` after the `app_setting exists` assertion:

```go
	var recommendationTables int
	if err := conn.GetContext(ctx, &recommendationTables,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'recommendation_run'"); err != nil {
		t.Fatalf("check recommendation_run table: %v", err)
	}
	if recommendationTables != 1 {
		t.Fatalf("expected recommendation_run table, got %d", recommendationTables)
	}
```

Modify `backend/internal/infrastructure/repository/portfolio_repo_test.go` in `TestPortfolioRepository_CreateGetListUpdateDelete` initial portfolio:

```go
	p := domain.Portfolio{
		Name:        "Growth",
		Description: "tech heavy",
		CashAmount:  300,
		RiskProfile: domain.RiskProfileAggressive,
		Holdings: []domain.Holding{
			{Code: "AAPL", Amount: 1000, CostAmount: 900, YesterdayGain: 12.5, HoldingGain: 100},
			{Code: "MSFT", Amount: 500, CostAmount: 450},
		},
	}
```

Add after the existing name/description assertion:

```go
	if got.CashAmount != 300 || got.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("unexpected portfolio cash/risk: %+v", got)
	}
	if got.Holdings[0].CostAmount != 900 || got.Holdings[0].YesterdayGain != 12.5 || got.Holdings[0].HoldingGain != 100 {
		t.Fatalf("holding display fields not persisted: %+v", got.Holdings[0])
	}
```

Modify the update block:

```go
	got.Name = "Growth v2"
	got.CashAmount = 120
	got.RiskProfile = domain.RiskProfileConservative
	got.Holdings = []domain.Holding{{Code: "NVDA", Amount: 2000, CostAmount: 1800, HoldingGain: 200}}
```

Add after reloaded name assertion:

```go
	if reloaded.CashAmount != 120 || reloaded.RiskProfile != domain.RiskProfileConservative {
		t.Fatalf("cash/risk not updated: %+v", reloaded)
	}
	if reloaded.Holdings[0].CostAmount != 1800 || reloaded.Holdings[0].HoldingGain != 200 {
		t.Fatalf("holding fields not updated: %+v", reloaded.Holdings[0])
	}
```

- [ ] **Step 2: Run persistence tests and confirm they fail**

Run:

```bash
cd backend
go test ./internal/infrastructure/db ./internal/infrastructure/repository
```

Expected: migration/repository tests fail because columns and recommendation tables do not exist.

- [ ] **Step 3: Add migration**

Create `backend/internal/infrastructure/db/migrations/006_recommendations.sql`:

```sql
ALTER TABLE portfolio ADD COLUMN cash_amount REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio ADD COLUMN risk_profile TEXT NOT NULL DEFAULT 'balanced';

ALTER TABLE portfolio_holding ADD COLUMN cost_amount REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio_holding ADD COLUMN yesterday_gain REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio_holding ADD COLUMN holding_gain REAL NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS recommendation_run (
  recommendation_run_id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  status TEXT NOT NULL,
  risk_profile TEXT NOT NULL,
  cash_amount REAL NOT NULL,
  total_asset_amount REAL NOT NULL,
  report_md TEXT NOT NULL DEFAULT '',
  warnings_json TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL,
  completed_at INTEGER,
  executed_at INTEGER,
  error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_recommendation_run_portfolio_created
  ON recommendation_run(portfolio_id, created_at DESC);

CREATE TABLE IF NOT EXISTS recommendation_target (
  recommendation_run_id TEXT NOT NULL REFERENCES recommendation_run(recommendation_run_id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  target_weight REAL NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  risk_note TEXT NOT NULL DEFAULT '',
  is_new INTEGER NOT NULL DEFAULT 0,
  validated INTEGER NOT NULL DEFAULT 0,
  warning TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (recommendation_run_id, code)
);

CREATE TABLE IF NOT EXISTS recommendation_action (
  recommendation_run_id TEXT NOT NULL REFERENCES recommendation_run(recommendation_run_id) ON DELETE CASCADE,
  action_type TEXT NOT NULL,
  code TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  amount REAL NOT NULL,
  current_weight REAL NOT NULL,
  target_weight REAL NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  executable INTEGER NOT NULL DEFAULT 0,
  warning TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (recommendation_run_id, action_type, code)
);
```

- [ ] **Step 4: Persist new portfolio fields**

Modify `backend/internal/infrastructure/repository/portfolio_repo.go`.

In `Create`, change the insert statement:

```go
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO portfolio (id, name, description, cash_amount, risk_profile, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, p.Name, p.Description, p.CashAmount, string(p.RiskProfile.Normalized()), now, now,
	); err != nil {
		return "", fmt.Errorf("portfolio create: insert: %w", err)
	}
```

Change `insertHoldings`:

```go
func insertHoldings(ctx context.Context, tx *sqlx.Tx, portfolioID string, holdings []domain.Holding) error {
	for i, h := range holdings {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO portfolio_holding (portfolio_id, code, amount, cost_amount, yesterday_gain, holding_gain, position) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			portfolioID, h.Code, h.Amount, h.CostAmount, h.YesterdayGain, h.HoldingGain, i,
		); err != nil {
			return fmt.Errorf("portfolio holdings insert: %w", err)
		}
	}
	return nil
}
```

Change `portfolioRow`:

```go
type portfolioRow struct {
	ID          string  `db:"id"`
	Name        string  `db:"name"`
	Description string  `db:"description"`
	CashAmount  float64 `db:"cash_amount"`
	RiskProfile string  `db:"risk_profile"`
	CreatedAt   int64   `db:"created_at"`
	UpdatedAt   int64   `db:"updated_at"`
}
```

Change SELECTs to include `cash_amount, risk_profile`:

```sql
SELECT id, name, description, cash_amount, risk_profile, created_at, updated_at FROM portfolio
```

Change `holdingsFor` row:

```go
	type hRow struct {
		Code          string  `db:"code"`
		Amount        float64 `db:"amount"`
		CostAmount    float64 `db:"cost_amount"`
		YesterdayGain float64 `db:"yesterday_gain"`
		HoldingGain   float64 `db:"holding_gain"`
	}
```

Change holding select:

```go
		`SELECT code, amount, cost_amount, yesterday_gain, holding_gain FROM portfolio_holding WHERE portfolio_id = ? ORDER BY position`, portfolioID); err != nil {
```

Change append:

```go
		out = append(out, domain.Holding{
			Code:          h.Code,
			Amount:        h.Amount,
			CostAmount:    h.CostAmount,
			YesterdayGain: h.YesterdayGain,
			HoldingGain:   h.HoldingGain,
		})
```

Change `Update` statement:

```go
	res, err := tx.ExecContext(ctx,
		`UPDATE portfolio SET name = ?, description = ?, cash_amount = ?, risk_profile = ?, updated_at = ? WHERE id = ?`,
		p.Name, p.Description, p.CashAmount, string(p.RiskProfile.Normalized()), now, p.ID)
```

Change `rowToPortfolio`:

```go
func rowToPortfolio(row portfolioRow, holdings []domain.Holding) domain.Portfolio {
	return domain.Portfolio{
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		CashAmount:  row.CashAmount,
		RiskProfile: domain.RiskProfile(row.RiskProfile).Normalized(),
		Holdings:    holdings,
		CreatedAt:   time.Unix(row.CreatedAt, 0).UTC(),
		UpdatedAt:   time.Unix(row.UpdatedAt, 0).UTC(),
	}
}
```

- [ ] **Step 5: Run persistence tests**

Run:

```bash
cd backend
gofmt -w internal/infrastructure/repository/portfolio_repo.go internal/infrastructure/repository/portfolio_repo_test.go internal/infrastructure/db/migrator_test.go
go test ./internal/infrastructure/db ./internal/infrastructure/repository
```

Expected: PASS for db and repository packages.

- [ ] **Step 6: Update application validation tests**

Modify `backend/internal/application/portfolio_management_service_test.go` valid create input:

```go
	id, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:        "Good",
		CashAmount:  200,
		RiskProfile: domain.RiskProfileAggressive,
		Holdings:    []domain.Holding{{Code: "aapl", Amount: 100, CostAmount: 90}},
	})
```

Add after loading `got`:

```go
	if got.CashAmount != 200 || got.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("expected cash/risk persisted, got %+v", got)
	}
	if got.Holdings[0].CostAmount != 90 {
		t.Fatalf("expected holding cost persisted, got %+v", got.Holdings[0])
	}
```

Add validation cases:

```go
	if _, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:        "P",
		CashAmount:  -1,
		RiskProfile: domain.RiskProfileBalanced,
	}); err == nil {
		t.Fatal("expected error for negative cash")
	}
	if _, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:        "P",
		CashAmount:  1,
		RiskProfile: domain.RiskProfile("wild"),
	}); err == nil {
		t.Fatal("expected error for invalid risk profile")
	}
```

- [ ] **Step 7: Update application service**

Modify command structs in `backend/internal/application/portfolio_management_service.go`:

```go
type CreatePortfolioCommand struct {
	Name        string
	Description string
	CashAmount  float64
	RiskProfile domain.RiskProfile
	Holdings    []domain.Holding
}

type UpdatePortfolioCommand struct {
	Name        string
	Description string
	CashAmount  float64
	RiskProfile domain.RiskProfile
	Holdings    []domain.Holding
}
```

Replace `validateHoldings`:

```go
func validateHoldings(in []domain.Holding) ([]domain.Holding, error) {
	out := make([]domain.Holding, 0, len(in))
	for _, h := range in {
		nh, err := domain.NormalizeHolding(h)
		if err != nil {
			return nil, err
		}
		out = append(out, nh)
	}
	return out, nil
}
```

Add helper:

```go
func validatePortfolioFinancials(cashAmount float64, riskProfile domain.RiskProfile) error {
	if cashAmount < 0 {
		return fmt.Errorf("%w: cash_amount must be non-negative", domain.ErrInvalidPortfolio)
	}
	if !riskProfile.Valid() {
		return fmt.Errorf("%w: invalid risk_profile", domain.ErrInvalidPortfolio)
	}
	return nil
}
```

Add `fmt` import.

In `Create` and `Update`, call:

```go
	if err := validatePortfolioFinancials(cmd.CashAmount, cmd.RiskProfile); err != nil {
		return "", err
	}
```

For `Update`, use `return err` form.

Pass new fields to `domain.Portfolio`:

```go
		CashAmount:  cmd.CashAmount,
		RiskProfile: cmd.RiskProfile.Normalized(),
```

- [ ] **Step 8: Update HTTP payloads and tests**

Modify `backend/internal/interfaces/http/handlers_portfolio.go`:

```go
type holdingPayload struct {
	Code          string  `json:"code"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}

type portfolioPayload struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	CashAmount  float64          `json:"cash_amount"`
	RiskProfile string           `json:"risk_profile"`
	Holdings    []holdingPayload `json:"holdings"`
}
```

Change `toDomainHoldings` append:

```go
		out = append(out, domain.Holding{
			Code:          h.Code,
			Amount:        h.Amount,
			CostAmount:    h.CostAmount,
			YesterdayGain: h.YesterdayGain,
			HoldingGain:   h.HoldingGain,
		})
```

Add fields to `portfolioListItem`:

```go
	CashAmount  float64 `json:"cash_amount"`
	RiskProfile string  `json:"risk_profile"`
```

Populate list response:

```go
			CashAmount: p.CashAmount, RiskProfile: string(p.RiskProfile.Normalized()),
```

Pass command fields in `Create` and `Update`:

```go
		CashAmount: req.CashAmount, RiskProfile: domain.RiskProfile(req.RiskProfile), Holdings: toDomainHoldings(req.Holdings),
```

Modify `backend/internal/interfaces/http/handlers_portfolio_test.go`.

In `fakePortfolioMgmt.Create`, keep the new fields:

```go
func (f *fakePortfolioMgmt) Create(_ context.Context, cmd application.CreatePortfolioCommand) (string, error) {
	f.created = domain.Portfolio{
		Name:        cmd.Name,
		Description: cmd.Description,
		CashAmount:  cmd.CashAmount,
		RiskProfile: cmd.RiskProfile,
		Holdings:    cmd.Holdings,
	}
	return "new-id", nil
}
```

Replace the request body in `TestCreatePortfolio`:

```go
	body, _ := json.Marshal(map[string]any{
		"name": "Growth", "description": "x", "cash_amount": 300, "risk_profile": "aggressive",
		"holdings": []map[string]any{{
			"code": "AAPL", "amount": 1000, "cost_amount": 900, "yesterday_gain": 12.5, "holding_gain": 100,
		}},
	})
```

Replace the final assertion in `TestCreatePortfolio`:

```go
	if mgmt.created.Name != "Growth" || mgmt.created.CashAmount != 300 || mgmt.created.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("create not forwarded: %+v", mgmt.created)
	}
	if len(mgmt.created.Holdings) != 1 || mgmt.created.Holdings[0].CostAmount != 900 || mgmt.created.Holdings[0].YesterdayGain != 12.5 || mgmt.created.Holdings[0].HoldingGain != 100 {
		t.Fatalf("holding fields not forwarded: %+v", mgmt.created.Holdings)
	}
```

- [ ] **Step 9: Run application and HTTP tests, then commit**

Run:

```bash
cd backend
gofmt -w internal/application/portfolio_management_service.go internal/application/portfolio_management_service_test.go internal/interfaces/http/handlers_portfolio.go internal/interfaces/http/handlers_portfolio_test.go
go test ./internal/application ./internal/interfaces/http
```

Expected: PASS.

Commit:

```bash
git add backend/internal/infrastructure/db/migrations/006_recommendations.sql backend/internal/infrastructure/db/migrator_test.go backend/internal/infrastructure/repository/portfolio_repo.go backend/internal/infrastructure/repository/portfolio_repo_test.go backend/internal/application/portfolio_management_service.go backend/internal/application/portfolio_management_service_test.go backend/internal/interfaces/http/handlers_portfolio.go backend/internal/interfaces/http/handlers_portfolio_test.go
git commit -m "feat: persist portfolio recommendation inputs"
```

---

### Task 3: Recommendation Repository

**Files:**
- Create: `backend/internal/infrastructure/repository/recommendation_repo.go`
- Create: `backend/internal/infrastructure/repository/recommendation_repo_test.go`

- [ ] **Step 1: Write failing repository tests**

Create `backend/internal/infrastructure/repository/recommendation_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newRecommendationReposForTest(t *testing.T) (*PortfolioRepository, *RecommendationRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewPortfolioRepository(conn), NewRecommendationRepository(conn)
}

func TestRecommendationRepositoryLifecycle(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	portfolioID, err := portfolioRepo.Create(ctx, domain.Portfolio{
		Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	runID, err := repo.Create(ctx, portfolioID, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	result := domain.RecommendationRun{
		PortfolioID: portfolioID, TriggeredBy: domain.TriggeredByManual,
		RiskProfile: domain.RiskProfileBalanced, CashAmount: 200, TotalAssetAmount: 1200,
		Targets: []domain.RecommendationTarget{{Code: "110011", Name: "Fund A", TargetWeight: 0.5, Reason: "core", Validated: true}},
		Actions: []domain.RecommendationAction{{Type: domain.RecommendationActionBuy, Code: "110011", Name: "Fund A", Amount: 100, CurrentWeight: 0.4, TargetWeight: 0.5, Reason: "rebalance", Executable: true}},
		Report: "report", Warnings: []string{"risk disclosure"},
	}
	if err := repo.Complete(ctx, runID, result); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	got, err := repo.Get(ctx, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != runID || got.Status != domain.RecommendationRunCompleted || got.Report != "report" {
		t.Fatalf("unexpected run: %+v", got)
	}
	if len(got.Targets) != 1 || len(got.Actions) != 1 || got.Warnings[0] != "risk disclosure" {
		t.Fatalf("run children not hydrated: %+v", got)
	}
	list, err := repo.ListByPortfolio(ctx, portfolioID, 10)
	if err != nil {
		t.Fatalf("ListByPortfolio: %v", err)
	}
	if len(list) != 1 || list[0].ID != runID || list[0].ActionsCount != 1 {
		t.Fatalf("unexpected list: %+v", list)
	}
}

func TestRecommendationRepositoryExecuteUpdatesPortfolioAtomically(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	portfolioID, _ := portfolioRepo.Create(ctx, domain.Portfolio{
		Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	})
	runID, _ := repo.Create(ctx, portfolioID, domain.TriggeredByManual)
	if err := repo.Complete(ctx, runID, domain.RecommendationRun{PortfolioID: portfolioID}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	updated := domain.Portfolio{
		ID: portfolioID, Name: "Core", CashAmount: 50, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 900}, {Code: "510300", Amount: 250}},
	}
	if err := repo.MarkExecuted(ctx, runID, updated); err != nil {
		t.Fatalf("MarkExecuted: %v", err)
	}
	got, _ := repo.Get(ctx, runID)
	if got.Status != domain.RecommendationRunExecuted || got.ExecutedAt == nil {
		t.Fatalf("expected executed run, got %+v", got)
	}
	portfolio, _ := portfolioRepo.Get(ctx, portfolioID)
	if portfolio.CashAmount != 50 || len(portfolio.Holdings) != 2 {
		t.Fatalf("portfolio not updated with execution: %+v", portfolio)
	}
}
```

- [ ] **Step 2: Run repository test and confirm it fails**

Run:

```bash
cd backend
go test ./internal/infrastructure/repository -run Recommendation
```

Expected: compile failure for `RecommendationRepository`.

- [ ] **Step 3: Implement repository**

Create `backend/internal/infrastructure/repository/recommendation_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type RecommendationRepository struct {
	db *sqlx.DB
}

func NewRecommendationRepository(conn *sqlx.DB) *RecommendationRepository {
	return &RecommendationRepository{db: conn}
}

type RecommendationRunSummary struct {
	ID               string                         `json:"id"`
	PortfolioID      string                         `json:"portfolio_id"`
	TriggeredBy      domain.TriggeredBy             `json:"triggered_by"`
	Status           domain.RecommendationRunStatus `json:"status"`
	RiskProfile      domain.RiskProfile             `json:"risk_profile"`
	TotalAssetAmount float64                        `json:"total_asset_amount"`
	ActionsCount     int                            `json:"actions_count"`
	WarningsCount    int                            `json:"warnings_count"`
	CreatedAt        time.Time                      `json:"created_at"`
	CompletedAt      *time.Time                     `json:"completed_at,omitempty"`
	ExecutedAt       *time.Time                     `json:"executed_at,omitempty"`
	ErrorMessage     string                         `json:"error_message"`
}

func (r *RecommendationRepository) Create(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO recommendation_run
		  (recommendation_run_id, portfolio_id, triggered_by, status, risk_profile, cash_amount, total_asset_amount, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, portfolioID, string(trigger), string(domain.RecommendationRunRunning), string(domain.RiskProfileBalanced), 0, 0, now); err != nil {
		return "", fmt.Errorf("recommendation run create: %w", err)
	}
	return id, nil
}

func (r *RecommendationRepository) Complete(ctx context.Context, id string, result domain.RecommendationRun) error {
	warnings, _ := json.Marshal(orEmptySlice(result.Warnings))
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("recommendation run complete: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE recommendation_run SET status = ?, risk_profile = ?, cash_amount = ?, total_asset_amount = ?,
		  report_md = ?, warnings_json = ?, completed_at = ?, error_message = ''
		WHERE recommendation_run_id = ?`,
		string(domain.RecommendationRunCompleted), string(result.RiskProfile.Normalized()), result.CashAmount,
		result.TotalAssetAmount, result.Report, string(warnings), now, id)
	if err != nil {
		return fmt.Errorf("recommendation run complete: update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := replaceTargets(ctx, tx, id, result.Targets); err != nil {
		return err
	}
	if err := replaceActions(ctx, tx, id, result.Actions); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *RecommendationRepository) Fail(ctx context.Context, id string, message string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE recommendation_run SET status = ?, completed_at = ?, error_message = ? WHERE recommendation_run_id = ?`,
		string(domain.RecommendationRunFailed), now, message, id)
	if err != nil {
		return fmt.Errorf("recommendation run fail: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
```

Append row mapping, child replacement, get/list, and execution:

```go
type recommendationRunRow struct {
	ID               string        `db:"recommendation_run_id"`
	PortfolioID      string        `db:"portfolio_id"`
	TriggeredBy      string        `db:"triggered_by"`
	Status           string        `db:"status"`
	RiskProfile      string        `db:"risk_profile"`
	CashAmount       float64       `db:"cash_amount"`
	TotalAssetAmount float64       `db:"total_asset_amount"`
	ReportMD         string        `db:"report_md"`
	WarningsJSON     string        `db:"warnings_json"`
	CreatedAt        int64         `db:"created_at"`
	CompletedAt      sql.NullInt64 `db:"completed_at"`
	ExecutedAt       sql.NullInt64 `db:"executed_at"`
	ErrorMessage     string        `db:"error_message"`
}

func (r *RecommendationRepository) Get(ctx context.Context, id string) (domain.RecommendationRun, error) {
	var row recommendationRunRow
	err := r.db.GetContext(ctx, &row, `SELECT * FROM recommendation_run WHERE recommendation_run_id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RecommendationRun{}, ErrNotFound
	}
	if err != nil {
		return domain.RecommendationRun{}, fmt.Errorf("recommendation run get: %w", err)
	}
	run := rowToRecommendationRun(row)
	targets, err := r.targetsFor(ctx, id)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	actions, err := r.actionsFor(ctx, id)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	run.Targets = targets
	run.Actions = actions
	return run, nil
}

func (r *RecommendationRepository) ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]RecommendationRunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []recommendationRunRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT * FROM recommendation_run WHERE portfolio_id = ? ORDER BY created_at DESC LIMIT ?`, portfolioID, limit); err != nil {
		return nil, fmt.Errorf("recommendation run list: %w", err)
	}
	out := make([]RecommendationRunSummary, 0, len(rows))
	for _, row := range rows {
		run := rowToRecommendationRun(row)
		actionCount, warningCount := 0, len(run.Warnings)
		_ = r.db.GetContext(ctx, &actionCount, `SELECT COUNT(*) FROM recommendation_action WHERE recommendation_run_id = ?`, run.ID)
		out = append(out, RecommendationRunSummary{
			ID: run.ID, PortfolioID: run.PortfolioID, TriggeredBy: run.TriggeredBy, Status: run.Status,
			RiskProfile: run.RiskProfile, TotalAssetAmount: run.TotalAssetAmount, ActionsCount: actionCount,
			WarningsCount: warningCount, CreatedAt: run.CreatedAt, CompletedAt: run.CompletedAt,
			ExecutedAt: run.ExecutedAt, ErrorMessage: run.ErrorMessage,
		})
	}
	return out, nil
}

func (r *RecommendationRepository) MarkExecuted(ctx context.Context, id string, portfolio domain.Portfolio) error {
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("recommendation run execute: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE portfolio SET cash_amount = ?, risk_profile = ?, updated_at = ? WHERE id = ?`,
		portfolio.CashAmount, string(portfolio.RiskProfile.Normalized()), now, portfolio.ID)
	if err != nil {
		return fmt.Errorf("recommendation run execute: update portfolio: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM portfolio_holding WHERE portfolio_id = ?`, portfolio.ID); err != nil {
		return fmt.Errorf("recommendation run execute: clear holdings: %w", err)
	}
	if err := insertHoldings(ctx, tx, portfolio.ID, portfolio.Holdings); err != nil {
		return err
	}
	res, err = tx.ExecContext(ctx,
		`UPDATE recommendation_run SET status = ?, executed_at = ? WHERE recommendation_run_id = ? AND status = ?`,
		string(domain.RecommendationRunExecuted), now, id, string(domain.RecommendationRunCompleted))
	if err != nil {
		return fmt.Errorf("recommendation run execute: mark executed: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrConflict
	}
	return tx.Commit()
}
```

Add `ErrConflict` to `backend/internal/infrastructure/repository/errors.go`:

```go
var ErrConflict = errors.New("conflict")
```

Append helper functions to `recommendation_repo.go`:

```go
func rowToRecommendationRun(row recommendationRunRow) domain.RecommendationRun {
	run := domain.RecommendationRun{
		ID: row.ID, PortfolioID: row.PortfolioID, TriggeredBy: domain.TriggeredBy(row.TriggeredBy),
		Status: domain.RecommendationRunStatus(row.Status), RiskProfile: domain.RiskProfile(row.RiskProfile).Normalized(),
		CashAmount: row.CashAmount, TotalAssetAmount: row.TotalAssetAmount, Report: row.ReportMD,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	if row.ExecutedAt.Valid {
		t := time.Unix(row.ExecutedAt.Int64, 0).UTC()
		run.ExecutedAt = &t
	}
	_ = json.Unmarshal([]byte(row.WarningsJSON), &run.Warnings)
	return run
}

func replaceTargets(ctx context.Context, tx *sqlx.Tx, runID string, targets []domain.RecommendationTarget) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recommendation_target WHERE recommendation_run_id = ?`, runID); err != nil {
		return fmt.Errorf("recommendation targets clear: %w", err)
	}
	for i, target := range targets {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO recommendation_target
			  (recommendation_run_id, code, name, target_weight, reason, risk_note, is_new, validated, warning, position)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, target.Code, target.Name, target.TargetWeight, target.Reason, target.RiskNote,
			boolInt(target.IsNew), boolInt(target.Validated), target.Warning, i); err != nil {
			return fmt.Errorf("recommendation target insert: %w", err)
		}
	}
	return nil
}

func replaceActions(ctx context.Context, tx *sqlx.Tx, runID string, actions []domain.RecommendationAction) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recommendation_action WHERE recommendation_run_id = ?`, runID); err != nil {
		return fmt.Errorf("recommendation actions clear: %w", err)
	}
	for i, action := range actions {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO recommendation_action
			  (recommendation_run_id, action_type, code, name, amount, current_weight, target_weight, reason, executable, warning, position)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, string(action.Type), action.Code, action.Name, action.Amount, action.CurrentWeight,
			action.TargetWeight, action.Reason, boolInt(action.Executable), action.Warning, i); err != nil {
			return fmt.Errorf("recommendation action insert: %w", err)
		}
	}
	return nil
}

func (r *RecommendationRepository) targetsFor(ctx context.Context, runID string) ([]domain.RecommendationTarget, error) {
	type row struct {
		Code string `db:"code"`; Name string `db:"name"`; TargetWeight float64 `db:"target_weight"`
		Reason string `db:"reason"`; RiskNote string `db:"risk_note"`; IsNew int `db:"is_new"`
		Validated int `db:"validated"`; Warning string `db:"warning"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `SELECT code, name, target_weight, reason, risk_note, is_new, validated, warning FROM recommendation_target WHERE recommendation_run_id = ? ORDER BY position`, runID); err != nil {
		return nil, fmt.Errorf("recommendation targets: %w", err)
	}
	out := make([]domain.RecommendationTarget, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.RecommendationTarget{Code: row.Code, Name: row.Name, TargetWeight: row.TargetWeight, Reason: row.Reason, RiskNote: row.RiskNote, IsNew: row.IsNew == 1, Validated: row.Validated == 1, Warning: row.Warning})
	}
	return out, nil
}

func (r *RecommendationRepository) actionsFor(ctx context.Context, runID string) ([]domain.RecommendationAction, error) {
	type row struct {
		Type string `db:"action_type"`; Code string `db:"code"`; Name string `db:"name"`; Amount float64 `db:"amount"`
		CurrentWeight float64 `db:"current_weight"`; TargetWeight float64 `db:"target_weight"`
		Reason string `db:"reason"`; Executable int `db:"executable"`; Warning string `db:"warning"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `SELECT action_type, code, name, amount, current_weight, target_weight, reason, executable, warning FROM recommendation_action WHERE recommendation_run_id = ? ORDER BY position`, runID); err != nil {
		return nil, fmt.Errorf("recommendation actions: %w", err)
	}
	out := make([]domain.RecommendationAction, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.RecommendationAction{Type: domain.RecommendationActionType(row.Type), Code: row.Code, Name: row.Name, Amount: row.Amount, CurrentWeight: row.CurrentWeight, TargetWeight: row.TargetWeight, Reason: row.Reason, Executable: row.Executable == 1, Warning: row.Warning})
	}
	return out, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
```

- [ ] **Step 4: Run repository tests and commit**

Run:

```bash
cd backend
gofmt -w internal/infrastructure/repository/errors.go internal/infrastructure/repository/recommendation_repo.go internal/infrastructure/repository/recommendation_repo_test.go
go test ./internal/infrastructure/repository
```

Expected: PASS.

Commit:

```bash
git add backend/internal/infrastructure/repository/errors.go backend/internal/infrastructure/repository/recommendation_repo.go backend/internal/infrastructure/repository/recommendation_repo_test.go
git commit -m "feat: persist recommendation runs"
```

---

### Task 4: AI Target Structurer And Fund/ETF Validator

**Files:**
- Create: `backend/internal/infrastructure/ai/recommendation_structurer.go`
- Create: `backend/internal/infrastructure/ai/recommendation_structurer_test.go`
- Create: `backend/internal/infrastructure/marketdata/fund_validator.go`
- Create: `backend/internal/infrastructure/marketdata/fund_validator_test.go`

- [ ] **Step 1: Write failing AI structurer test**

Create `backend/internal/infrastructure/ai/recommendation_structurer_test.go`:

```go
package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeRecommendationGenerator struct {
	response string
	system   string
	user     string
}

func (f *fakeRecommendationGenerator) GenerateText(_ context.Context, systemPrompt string, userPrompt string, _ domain.AIConfig) (string, error) {
	f.system = systemPrompt
	f.user = userPrompt
	return f.response, nil
}

func TestRecommendationStructurerParsesStrictJSON(t *testing.T) {
	generator := &fakeRecommendationGenerator{response: `{"targets":[{"code":"510300","name":"沪深300ETF","target_weight":0.3,"reason":"宽基配置","risk_note":"权益波动","is_new":true}],"report":"报告","warnings":["仅供研究"]}`}
	structurer := NewRecommendationStructurerWithGenerator(generator)
	draft, err := structurer.RecommendTargets(context.Background(), domain.RecommendationInput{
		Portfolio: domain.Portfolio{Name: "核心", CashAmount: 100},
		Rules: domain.RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.3, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100},
	}, domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	if len(draft.Targets) != 1 || draft.Targets[0].Code != "510300" || draft.Report != "报告" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if !strings.Contains(generator.system, "只输出 JSON 对象") || !strings.Contains(generator.user, "只能推荐基金/ETF") {
		t.Fatalf("prompt did not include strict constraints: system=%q user=%q", generator.system, generator.user)
	}
}
```

- [ ] **Step 2: Implement AI structurer**

Create `backend/internal/infrastructure/ai/recommendation_structurer.go`:

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

type RecommendationStructurer struct {
	generator TextGenerator
}

func NewRecommendationStructurer() RecommendationStructurer {
	return NewRecommendationStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewRecommendationStructurerWithGenerator(generator TextGenerator) RecommendationStructurer {
	return RecommendationStructurer{generator: generator}
}

func (s RecommendationStructurer) RecommendTargets(ctx context.Context, input domain.RecommendationInput, config domain.AIConfig) (domain.RecommendationDraft, error) {
	systemPrompt := `你是一个谨慎的基金/ETF组合调仓助手。只输出 JSON 对象，不输出 Markdown、解释或代码块。`
	userPrompt := buildRecommendationUserPrompt(input)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.RecommendationDraft{}, err
	}
	var draft domain.RecommendationDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &draft); err != nil {
		return domain.RecommendationDraft{}, fmt.Errorf("parse recommendation JSON: %w", err)
	}
	return draft, nil
}

func buildRecommendationUserPrompt(input domain.RecommendationInput) string {
	payload, _ := json.MarshalIndent(input, "", "  ")
	return `请根据以下组合、行情、资讯摘要和风险规则生成目标仓位。
约束：
1. 只能推荐基金/ETF，不要推荐个股、港股、美股或加密资产；
2. 输出字段必须为 targets, report, warnings；
3. targets 每项字段为 code, name, target_weight, reason, risk_note, is_new；
4. target_weight 使用 0 到 1 的小数；
5. 不要输出买卖金额，买卖金额由系统计算；
6. 不得承诺收益，必须保留风险提示。

输入:
` + string(payload)
}
```

- [ ] **Step 3: Write failing validator test**

Create `backend/internal/infrastructure/marketdata/fund_validator_test.go`:

```go
package marketdata

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeQuoteProvider struct {
	quote domain.AssetQuote
	err   error
}

func (f fakeQuoteProvider) Quote(_ context.Context, code string, _ string) (domain.AssetQuote, error) {
	if f.err != nil {
		return domain.AssetQuote{}, f.err
	}
	f.quote.Code = code
	return f.quote, nil
}

func TestFundETFValidatorRequiresSixDigitFundQuote(t *testing.T) {
	validator := NewFundETFValidator(fakeQuoteProvider{quote: domain.AssetQuote{Source: "EastMoney", Name: "沪深300ETF", NetValue: "1.23"}})
	quote, ok, err := validator.ValidateFundOrETF(context.Background(), "510300", "")
	if err != nil || !ok {
		t.Fatalf("expected valid fund quote, ok=%v err=%v", ok, err)
	}
	if quote.Code != "510300" {
		t.Fatalf("unexpected quote: %+v", quote)
	}

	if _, ok, err := validator.ValidateFundOrETF(context.Background(), "AAPL", ""); err != nil || ok {
		t.Fatalf("expected non-six-digit code to be rejected without provider error, ok=%v err=%v", ok, err)
	}

	failing := NewFundETFValidator(fakeQuoteProvider{err: errors.New("not found")})
	if _, ok, err := failing.ValidateFundOrETF(context.Background(), "510300", ""); err == nil || ok {
		t.Fatalf("expected failed quote validation, ok=%v err=%v", ok, err)
	}
}
```

- [ ] **Step 4: Implement validator**

Create `backend/internal/infrastructure/marketdata/fund_validator.go`:

```go
package marketdata

import (
	"context"
	"fmt"
	"regexp"

	"market-backend/internal/domain"
)

type FundQuoteProvider interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

type FundETFValidator struct {
	provider FundQuoteProvider
}

func NewFundETFValidator(provider FundQuoteProvider) FundETFValidator {
	return FundETFValidator{provider: provider}
}

func (v FundETFValidator) ValidateFundOrETF(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, bool, error) {
	normalizedCode := domain.NormalizeCode(code)
	if matched, _ := regexp.MatchString(`^\d{6}$`, normalizedCode); !matched {
		return domain.AssetQuote{}, false, nil
	}
	quote, err := v.provider.Quote(ctx, normalizedCode, tushareToken)
	if err != nil {
		return domain.AssetQuote{}, false, fmt.Errorf("validate fund/ETF %s: %w", normalizedCode, err)
	}
	if quote.Code == "" {
		quote.Code = normalizedCode
	}
	return quote, true, nil
}
```

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd backend
gofmt -w internal/infrastructure/ai/recommendation_structurer.go internal/infrastructure/ai/recommendation_structurer_test.go internal/infrastructure/marketdata/fund_validator.go internal/infrastructure/marketdata/fund_validator_test.go
go test ./internal/infrastructure/ai ./internal/infrastructure/marketdata
```

Expected: PASS.

Commit:

```bash
git add backend/internal/infrastructure/ai/recommendation_structurer.go backend/internal/infrastructure/ai/recommendation_structurer_test.go backend/internal/infrastructure/marketdata/fund_validator.go backend/internal/infrastructure/marketdata/fund_validator_test.go
git commit -m "feat: structure recommendation targets"
```

---

### Task 5: Recommendation Application Service

**Files:**
- Create: `backend/internal/application/recommendation_service.go`
- Create: `backend/internal/application/recommendation_service_test.go`

- [ ] **Step 1: Write failing service tests**

Create `backend/internal/application/recommendation_service_test.go`:

```go
package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeRecommendationPortfolioRepo struct {
	portfolio domain.Portfolio
	executed  domain.Portfolio
}

func (f *fakeRecommendationPortfolioRepo) Create(_ context.Context, p domain.Portfolio) (string, error) {
	f.portfolio = p
	return "p1", nil
}
func (f *fakeRecommendationPortfolioRepo) Get(_ context.Context, id string) (domain.Portfolio, error) {
	if id != f.portfolio.ID {
		return domain.Portfolio{}, ErrPortfolioNotFound
	}
	return f.portfolio, nil
}
func (f *fakeRecommendationPortfolioRepo) List(_ context.Context) ([]domain.Portfolio, error) {
	return []domain.Portfolio{f.portfolio}, nil
}
func (f *fakeRecommendationPortfolioRepo) Update(_ context.Context, p domain.Portfolio) error {
	f.executed = p
	f.portfolio = p
	return nil
}
func (f *fakeRecommendationPortfolioRepo) Delete(_ context.Context, _ string) error { return nil }

type fakeRecommendationRepo struct {
	store   map[string]domain.RecommendationRun
	executed domain.Portfolio
	counter int
}

func newFakeRecommendationRepo() *fakeRecommendationRepo {
	return &fakeRecommendationRepo{store: map[string]domain.RecommendationRun{}}
}
func (f *fakeRecommendationRepo) Create(_ context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	f.counter++
	id := "r1"
	if f.counter > 1 {
		id = "r2"
	}
	f.store[id] = domain.RecommendationRun{ID: id, PortfolioID: portfolioID, TriggeredBy: trigger, Status: domain.RecommendationRunRunning}
	return id, nil
}
func (f *fakeRecommendationRepo) Complete(_ context.Context, id string, result domain.RecommendationRun) error {
	result.ID = id
	result.Status = domain.RecommendationRunCompleted
	f.store[id] = result
	return nil
}
func (f *fakeRecommendationRepo) Fail(_ context.Context, id string, message string) error {
	run := f.store[id]
	run.Status = domain.RecommendationRunFailed
	run.ErrorMessage = message
	f.store[id] = run
	return nil
}
func (f *fakeRecommendationRepo) Get(_ context.Context, id string) (domain.RecommendationRun, error) {
	run, ok := f.store[id]
	if !ok {
		return domain.RecommendationRun{}, repository.ErrNotFound
	}
	return run, nil
}
func (f *fakeRecommendationRepo) ListByPortfolio(_ context.Context, _ string, _ int) ([]repository.RecommendationRunSummary, error) {
	return []repository.RecommendationRunSummary{}, nil
}
func (f *fakeRecommendationRepo) MarkExecuted(_ context.Context, id string, portfolio domain.Portfolio) error {
	run := f.store[id]
	run.Status = domain.RecommendationRunExecuted
	f.store[id] = run
	f.executed = portfolio
	return nil
}

type fakeRecommendationConfig struct{ ai domain.AIConfig }

func (f fakeRecommendationConfig) GetAIConfig(_ context.Context) (domain.AIConfig, error) { return f.ai, nil }
func (f fakeRecommendationConfig) GetSourceConfig(_ context.Context) (domain.SourceConfig, error) {
	return domain.DefaultSourceConfig(), nil
}

type fakeRecommendationAI struct{ draft domain.RecommendationDraft }

func (f fakeRecommendationAI) RecommendTargets(_ context.Context, _ domain.RecommendationInput, _ domain.AIConfig) (domain.RecommendationDraft, error) {
	return f.draft, nil
}

type fakeRecommendationValidator struct {
	valid bool
	quote domain.AssetQuote
}

func (f fakeRecommendationValidator) ValidateFundOrETF(_ context.Context, _ string, _ string) (domain.AssetQuote, bool, error) {
	return f.quote, f.valid, nil
}

type fakeRecommendationQuotes struct{ quote domain.AssetQuote }

func (f fakeRecommendationQuotes) Quote(_ context.Context, code string, _ string) (domain.AssetQuote, error) {
	q := f.quote
	if q.Code == "" {
		q.Code = code
	}
	return q, nil
}

func newTestRecommendationService(repo *fakeRecommendationRepo, ai fakeRecommendationAI) *RecommendationService {
	return NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
			ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
			Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
		}},
		Runs: repo,
		Config: fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"}},
		AI: ai,
		Validator: fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{Code: "510300", Name: "沪深300ETF", NetValue: "1.2"}},
		Quotes: fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "Fund A", NetValue: "1.1"}},
	})
}

func TestRecommendationServiceGenerateCompletesRun(t *testing.T) {
	ctx := context.Background()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	}}
	repo := newFakeRecommendationRepo()
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: portfolios,
		Runs: repo,
		Config: fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"}},
		AI: fakeRecommendationAI{draft: domain.RecommendationDraft{
			Targets: []domain.RecommendationTarget{{Code: "510300", Name: "沪深300ETF", TargetWeight: 0.25, Reason: "宽基", IsNew: true}},
			Report: "report",
		}},
		Validator: fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{Code: "510300", Name: "沪深300ETF", NetValue: "1.2"}},
		Quotes: fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "Fund A", NetValue: "1.1"}},
	})
	id, err := svc.Generate(ctx, GenerateRecommendationArgs{PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	run := repo.store[id]
	if run.Status != domain.RecommendationRunCompleted || len(run.Actions) == 0 || run.Report != "report" {
		t.Fatalf("run not completed: %+v", run)
	}
}

func TestRecommendationServiceGenerateTurnsInvalidNewTargetIntoWatch(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{draft: domain.RecommendationDraft{
		Targets: []domain.RecommendationTarget{{Code: "BAD", Name: "Bad", TargetWeight: 0.2, Reason: "ai"}},
	}})
	svc.validator = fakeRecommendationValidator{valid: false}
	id, err := svc.Generate(ctx, GenerateRecommendationArgs{PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if repo.store[id].Actions[0].Type != domain.RecommendationActionWatch {
		t.Fatalf("invalid target should be watch, got %+v", repo.store[id].Actions)
	}
}

func TestRecommendationServiceExecuteUpdatesPortfolio(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	}}
	repo.store["r1"] = domain.RecommendationRun{
		ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "110011", Amount: 100, Executable: true},
			{Type: domain.RecommendationActionBuy, Code: "510300", Amount: 150, Executable: true},
		},
	}
	svc := NewRecommendationService(RecommendationServiceArgs{Portfolios: portfolios, Runs: repo})
	if err := svc.Execute(ctx, "r1"); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if repo.executed.CashAmount != 150 {
		t.Fatalf("expected cash 150 after sell 100 and buy 150, got %+v", repo.executed)
	}
	if len(repo.executed.Holdings) != 2 {
		t.Fatalf("expected new holding added, got %+v", repo.executed.Holdings)
	}
}
```

- [ ] **Step 2: Run service tests and confirm they fail**

Run:

```bash
cd backend
go test ./internal/application -run Recommendation
```

Expected: compile failure for `RecommendationService`.

- [ ] **Step 3: Implement service interfaces and constructor**

Create `backend/internal/application/recommendation_service.go`:

```go
package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

var ErrRecommendationConflict = errors.New("recommendation conflict")

type RecommendationRepo interface {
	Create(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error)
	Complete(ctx context.Context, id string, result domain.RecommendationRun) error
	Fail(ctx context.Context, id string, message string) error
	Get(ctx context.Context, id string) (domain.RecommendationRun, error)
	ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]repository.RecommendationRunSummary, error)
	MarkExecuted(ctx context.Context, id string, portfolio domain.Portfolio) error
}

type RecommendationAI interface {
	RecommendTargets(ctx context.Context, input domain.RecommendationInput, config domain.AIConfig) (domain.RecommendationDraft, error)
}

type FundETFValidator interface {
	ValidateFundOrETF(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, bool, error)
}

type RecommendationQuoteProvider interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

type RecommendationServiceArgs struct {
	Portfolios PortfolioRepo
	Runs       RecommendationRepo
	Config     ConfigSource
	AI         RecommendationAI
	Validator  FundETFValidator
	Quotes     RecommendationQuoteProvider
	Now        func() time.Time
}

type RecommendationService struct {
	portfolios PortfolioRepo
	runs       RecommendationRepo
	config     ConfigSource
	ai         RecommendationAI
	validator  FundETFValidator
	quotes     RecommendationQuoteProvider
	now        func() time.Time
}

func NewRecommendationService(args RecommendationServiceArgs) *RecommendationService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &RecommendationService{portfolios: args.Portfolios, runs: args.Runs, config: args.Config, ai: args.AI, validator: args.Validator, quotes: args.Quotes, now: now}
}

type GenerateRecommendationArgs struct {
	PortfolioID string
	TriggeredBy domain.TriggeredBy
}
```

- [ ] **Step 4: Implement Generate/List/Get**

Append:

```go
func (s *RecommendationService) Generate(ctx context.Context, args GenerateRecommendationArgs) (string, error) {
	if args.TriggeredBy == "" {
		args.TriggeredBy = domain.TriggeredByManual
	}
	portfolio, err := s.portfolios.Get(ctx, args.PortfolioID)
	if err != nil {
		return "", err
	}
	if len(portfolio.Holdings) == 0 && portfolio.CashAmount <= 0 {
		return "", fmt.Errorf("%w: portfolio has no holdings or cash", domain.ErrInvalidPortfolio)
	}
	if !portfolio.RiskProfile.Valid() {
		return "", fmt.Errorf("%w: invalid risk_profile", domain.ErrInvalidPortfolio)
	}
	aiConfig, err := s.config.GetAIConfig(ctx)
	if err != nil {
		return "", err
	}
	if err := aiConfig.Validate(); err != nil {
		return "", err
	}
	runID, err := s.runs.Create(ctx, portfolio.ID, args.TriggeredBy)
	if err != nil {
		return "", err
	}
	result, err := s.buildRecommendation(ctx, portfolio, args.TriggeredBy, aiConfig)
	if err != nil {
		if failErr := s.runs.Fail(ctx, runID, err.Error()); failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}
	if err := s.runs.Complete(ctx, runID, result); err != nil {
		return runID, err
	}
	return runID, nil
}

func (s *RecommendationService) ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]repository.RecommendationRunSummary, error) {
	return s.runs.ListByPortfolio(ctx, portfolioID, limit)
}

func (s *RecommendationService) Get(ctx context.Context, id string) (domain.RecommendationRun, error) {
	return s.runs.Get(ctx, id)
}
```

Append `buildRecommendation`:

```go
func (s *RecommendationService) buildRecommendation(ctx context.Context, portfolio domain.Portfolio, trigger domain.TriggeredBy, aiConfig domain.AIConfig) (domain.RecommendationRun, error) {
	rules := domain.RulesForRiskProfile(portfolio.RiskProfile)
	quotes := make([]domain.AnalyzedHolding, 0, len(portfolio.Holdings))
	positions := make([]domain.CurrentPosition, 0, len(portfolio.Holdings))
	total := portfolio.CashAmount
	for _, holding := range portfolio.Holdings {
		quote := domain.AssetQuote{Code: holding.Code, Name: holding.Code}
		if s.quotes != nil {
			got, err := s.quotes.Quote(ctx, holding.Code, aiConfig.TushareToken)
			if err == nil {
				quote = got
			}
		}
		quotes = append(quotes, domain.AnalyzedHolding{Code: holding.Code, Amount: holding.Amount, Quote: quote})
		positions = append(positions, domain.CurrentPosition{Code: holding.Code, Name: quote.Name, Amount: holding.Amount})
		total += holding.Amount
	}
	input := domain.RecommendationInput{Portfolio: portfolio, Quotes: quotes, Rules: rules}
	draft, err := s.ai.RecommendTargets(ctx, input, aiConfig)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	targets, warnings := s.validateTargets(ctx, draft.Targets, portfolio, aiConfig)
	actions, computeWarnings := domain.ComputeRecommendationActions(domain.ComputeRecommendationActionsArgs{
		Positions: positions, Targets: targets, CashAmount: portfolio.CashAmount, Rules: rules,
	})
	warnings = append(warnings, draft.Warnings...)
	warnings = append(warnings, computeWarnings...)
	return domain.RecommendationRun{
		PortfolioID: portfolio.ID, TriggeredBy: trigger, Status: domain.RecommendationRunCompleted,
		RiskProfile: portfolio.RiskProfile.Normalized(), CashAmount: portfolio.CashAmount,
		TotalAssetAmount: total, Targets: targets, Actions: actions, Report: draft.Report, Warnings: warnings,
	}, nil
}
```

Append `validateTargets`:

```go
func (s *RecommendationService) validateTargets(ctx context.Context, targets []domain.RecommendationTarget, portfolio domain.Portfolio, aiConfig domain.AIConfig) ([]domain.RecommendationTarget, []string) {
	existing := map[string]struct{}{}
	for _, holding := range portfolio.Holdings {
		existing[domain.NormalizeCode(holding.Code)] = struct{}{}
	}
	out := make([]domain.RecommendationTarget, 0, len(targets))
	warnings := []string{}
	for _, target := range targets {
		target.Code = domain.NormalizeCode(target.Code)
		if target.Code == "" {
			target.Validated = false
			target.Warning = "代码为空"
			warnings = append(warnings, "AI 推荐了空代码标的")
			out = append(out, target)
			continue
		}
		_, target.IsNew = existing[target.Code]
		target.IsNew = !target.IsNew
		if s.validator == nil {
			target.Validated = true
			out = append(out, target)
			continue
		}
		quote, ok, err := s.validator.ValidateFundOrETF(ctx, target.Code, aiConfig.TushareToken)
		if err != nil || !ok {
			target.Validated = false
			target.Warning = "基金/ETF 校验失败"
			if err != nil {
				target.Warning = err.Error()
			}
			warnings = append(warnings, fmt.Sprintf("%s 未通过基金/ETF 校验", target.Code))
			out = append(out, target)
			continue
		}
		target.Validated = true
		if target.Name == "" {
			target.Name = quote.Name
		}
		out = append(out, target)
	}
	return out, warnings
}
```

- [ ] **Step 5: Implement Execute**

Append:

```go
func (s *RecommendationService) Execute(ctx context.Context, id string) error {
	run, err := s.runs.Get(ctx, id)
	if err != nil {
		return err
	}
	if run.Status != domain.RecommendationRunCompleted || run.ExecutedAt != nil {
		return ErrRecommendationConflict
	}
	portfolio, err := s.portfolios.Get(ctx, run.PortfolioID)
	if err != nil {
		return err
	}
	updated, err := applyRecommendationActions(portfolio, run.Actions)
	if err != nil {
		return err
	}
	if err := s.runs.MarkExecuted(ctx, id, updated); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return ErrRecommendationConflict
		}
		return err
	}
	return nil
}

func applyRecommendationActions(portfolio domain.Portfolio, actions []domain.RecommendationAction) (domain.Portfolio, error) {
	amounts := map[string]domain.Holding{}
	order := []string{}
	for _, holding := range portfolio.Holdings {
		code := domain.NormalizeCode(holding.Code)
		holding.Code = code
		amounts[code] = holding
		order = append(order, code)
	}
	cash := portfolio.CashAmount
	for _, action := range actions {
		if !action.Executable {
			continue
		}
		code := domain.NormalizeCode(action.Code)
		if action.Amount < 0 {
			return domain.Portfolio{}, fmt.Errorf("%w: action amount must be non-negative", domain.ErrInvalidRecommendation)
		}
		holding := amounts[code]
		switch action.Type {
		case domain.RecommendationActionSell:
			if holding.Amount+0.0001 < action.Amount {
				return domain.Portfolio{}, ErrRecommendationConflict
			}
			holding.Amount = domainAmountRound(holding.Amount - action.Amount)
			cash = domainAmountRound(cash + action.Amount)
			amounts[code] = holding
		case domain.RecommendationActionBuy:
			if cash+0.0001 < action.Amount {
				return domain.Portfolio{}, ErrRecommendationConflict
			}
			if holding.Code == "" {
				holding = domain.Holding{Code: code}
				order = append(order, code)
			}
			holding.Amount = domainAmountRound(holding.Amount + action.Amount)
			cash = domainAmountRound(cash - action.Amount)
			amounts[code] = holding
		}
	}
	holdings := make([]domain.Holding, 0, len(order))
	for _, code := range order {
		holding := amounts[code]
		if holding.Amount > 0.009 {
			holdings = append(holdings, holding)
		}
	}
	portfolio.CashAmount = cash
	portfolio.Holdings = holdings
	return portfolio, nil
}

func domainAmountRound(value float64) float64 {
	return math.Round(value*100) / 100
}
```

Add `math` import.

- [ ] **Step 6: Run service tests and commit**

Run:

```bash
cd backend
gofmt -w internal/application/recommendation_service.go internal/application/recommendation_service_test.go
go test ./internal/application -run Recommendation
```

Expected: PASS.

Commit:

```bash
git add backend/internal/application/recommendation_service.go backend/internal/application/recommendation_service_test.go
git commit -m "feat: generate and execute recommendations"
```

---

### Task 6: Recommendation HTTP Routes, Main Wiring, And Scheduler

**Files:**
- Create: `backend/internal/interfaces/http/handlers_recommendation.go`
- Create: `backend/internal/interfaces/http/handlers_recommendation_test.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/internal/interfaces/http/router_test.go`
- Modify: `backend/main.go`
- Modify: `backend/main_test.go`

- [ ] **Step 1: Write failing handler tests**

Create `backend/internal/interfaces/http/handlers_recommendation_test.go`:

```go
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeRecommendationUseCase struct {
	executeErr error
}

func newFakeRecommendationUseCase() *fakeRecommendationUseCase {
	return &fakeRecommendationUseCase{}
}

func (f *fakeRecommendationUseCase) Generate(_ context.Context, args application.GenerateRecommendationArgs) (string, error) {
	if args.PortfolioID != "p1" {
		return "", application.ErrPortfolioNotFound
	}
	return "r1", nil
}

func (f *fakeRecommendationUseCase) ListByPortfolio(_ context.Context, portfolioID string, _ int) ([]repository.RecommendationRunSummary, error) {
	return []repository.RecommendationRunSummary{{
		ID: "r1", PortfolioID: portfolioID, Status: domain.RecommendationRunCompleted, ActionsCount: 2,
	}}, nil
}

func (f *fakeRecommendationUseCase) Get(_ context.Context, id string) (domain.RecommendationRun, error) {
	return domain.RecommendationRun{
		ID: id, PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{{Type: domain.RecommendationActionBuy, Code: "510300", Amount: 100, Executable: true}},
	}, nil
}

func (f *fakeRecommendationUseCase) Execute(_ context.Context, _ string) error {
	return f.executeErr
}

func TestRecommendationHandlerGenerateListGetExecute(t *testing.T) {
	useCase := newFakeRecommendationUseCase()
	router := NewRouter(RouterArgs{
		RecommendationHandler: NewRecommendationHandler(useCase),
		AllowedOrigins: []string{"http://localhost:5173"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/recommendations", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created["id"] != "r1" {
		t.Fatalf("unexpected create response: %#v", created)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/recommendations", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected list 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/recommendation-runs/r1", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected get 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/recommendation-runs/r1/execute", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected execute 200, got %d", rec.Code)
	}
}

func TestRecommendationHandlerExecuteConflict(t *testing.T) {
	useCase := newFakeRecommendationUseCase()
	useCase.executeErr = application.ErrRecommendationConflict
	router := NewRouter(RouterArgs{RecommendationHandler: NewRecommendationHandler(useCase), AllowedOrigins: []string{"http://localhost:5173"}})
	req := httptest.NewRequest(http.MethodPost, "/api/recommendation-runs/r1/execute", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d body=%s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 2: Implement handler and routes**

Create `backend/internal/interfaces/http/handlers_recommendation.go`:

```go
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type RecommendationUseCase interface {
	Generate(ctx context.Context, args application.GenerateRecommendationArgs) (string, error)
	ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]repository.RecommendationRunSummary, error)
	Get(ctx context.Context, id string) (domain.RecommendationRun, error)
	Execute(ctx context.Context, id string) error
}

type RecommendationHandler struct {
	useCase RecommendationUseCase
}

func NewRecommendationHandler(useCase RecommendationUseCase) RecommendationHandler {
	return RecommendationHandler{useCase: useCase}
}

func (h RecommendationHandler) Generate(c *gin.Context) {
	id, err := h.useCase.Generate(c.Request.Context(), application.GenerateRecommendationArgs{
		PortfolioID: c.Param("id"),
		TriggeredBy: domain.TriggeredByManual,
	})
	if err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h RecommendationHandler) ListByPortfolio(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.useCase.ListByPortfolio(c.Request.Context(), c.Param("id"), limit)
	if err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h RecommendationHandler) Get(c *gin.Context) {
	run, err := h.useCase.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h RecommendationHandler) Execute(c *gin.Context) {
	if err := h.useCase.Execute(c.Request.Context(), c.Param("id")); err != nil {
		writeRecommendationError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func writeRecommendationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound), errors.Is(err, application.ErrPortfolioNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, application.ErrRecommendationConflict), errors.Is(err, repository.ErrConflict):
		writeError(c, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrInvalidPortfolio), errors.Is(err, domain.ErrInvalidHolding), errors.Is(err, domain.ErrInvalidRecommendation):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

Modify `backend/internal/interfaces/http/router.go`:

```go
type RouterArgs struct {
	PortfolioUseCase       PortfolioUseCase
	SettingsUseCase        SettingsUseCase
	PortfolioHandler       PortfolioHandler
	RecommendationHandler  RecommendationHandler
	WatchlistHandler       WatchlistHandler
```

Add routes near portfolio routes:

```go
		api.POST("/portfolios/:id/recommendations", args.RecommendationHandler.Generate)
		api.GET("/portfolios/:id/recommendations", args.RecommendationHandler.ListByPortfolio)
		api.GET("/recommendation-runs/:id", args.RecommendationHandler.Get)
		api.POST("/recommendation-runs/:id/execute", args.RecommendationHandler.Execute)
```

- [ ] **Step 3: Wire main and scheduler**

Modify `backend/main.go` after `reportService` construction:

```go
	recommendationRepo := repository.NewRecommendationRepository(conn)
	recommendationService := application.NewRecommendationService(application.RecommendationServiceArgs{
		Portfolios: portfolioRepo,
		Runs:       recommendationRepo,
		Config:     settingsService,
		AI:         ai.NewRecommendationStructurer(),
		Validator:  marketdata.NewFundETFValidator(marketProvider),
		Quotes:     marketProvider,
	})
```

Place it after `portfolioRepo` is defined; if needed move this block below `portfolioRepo := repository.NewPortfolioRepository(conn)`.

Register scheduler handler:

```go
	scheduleService.RegisterHandler(domain.JobKindGenerateRecommendation, func(ctx context.Context, job domain.ScheduledJob) error {
		var p domain.GenerateRecommendationPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return fmt.Errorf("bad payload: %w", err)
		}
		if p.PortfolioID == "" {
			return fmt.Errorf("payload missing portfolio_id")
		}
		_, err := recommendationService.Generate(ctx, application.GenerateRecommendationArgs{
			PortfolioID: p.PortfolioID,
			TriggeredBy: domain.TriggeredByScheduled,
		})
		return err
	})
```

Pass handler to router:

```go
		RecommendationHandler:  httpapi.NewRecommendationHandler(recommendationService),
```

- [ ] **Step 4: Run HTTP/main tests and commit**

Run:

```bash
cd backend
gofmt -w internal/interfaces/http/handlers_recommendation.go internal/interfaces/http/handlers_recommendation_test.go internal/interfaces/http/router.go main.go
go test ./internal/interfaces/http ./...
```

Expected: PASS. If existing tests outside this change fail because of local uncommitted work, capture the failing package and rerun the directly affected packages successfully before continuing.

Commit:

```bash
git add backend/internal/interfaces/http/handlers_recommendation.go backend/internal/interfaces/http/handlers_recommendation_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "feat: expose recommendation APIs"
```

---

### Task 7: Frontend Portfolio Inputs And Recommendation API Client

**Files:**
- Modify: `frontend/src/lib/portfolio-api.ts`
- Create: `frontend/src/lib/recommendation-api.ts`
- Create: `frontend/src/lib/recommendation-api.test.ts`
- Modify: `frontend/src/pages/PortfolioFormPage.tsx`
- Modify: `frontend/src/pages/PortfolioFormPage.test.tsx`

- [ ] **Step 1: Write failing API client test**

Create `frontend/src/lib/recommendation-api.test.ts`:

```ts
import { describe, expect, it, vi } from 'vitest'
import axios from 'axios'
import { executeRecommendation, generateRecommendation, getRecommendationRun, listRecommendations } from './recommendation-api'

vi.mock('axios')

describe('recommendation-api', () => {
  it('calls recommendation endpoints', async () => {
    const get = vi.fn()
      .mockResolvedValueOnce({ data: [{ id: 'r1' }] })
      .mockResolvedValueOnce({ data: { id: 'r1', actions: [] } })
    const post = vi.fn().mockResolvedValueOnce({ data: { id: 'r1' } }).mockResolvedValueOnce({ data: undefined })
    vi.mocked(axios.create).mockReturnValue({ get, post } as never)

    await expect(generateRecommendation('p1')).resolves.toEqual({ id: 'r1' })
    await expect(listRecommendations('p1')).resolves.toEqual([{ id: 'r1' }])
    await expect(getRecommendationRun('r1')).resolves.toEqual({ id: 'r1', actions: [] })
    await expect(executeRecommendation('r1')).resolves.toBeUndefined()

    expect(post).toHaveBeenNthCalledWith(1, '/portfolios/p1/recommendations')
    expect(get).toHaveBeenNthCalledWith(1, '/portfolios/p1/recommendations', { params: { limit: 50 } })
    expect(get).toHaveBeenNthCalledWith(2, '/recommendation-runs/r1')
    expect(post).toHaveBeenNthCalledWith(2, '/recommendation-runs/r1/execute')
  })
})
```

- [ ] **Step 2: Implement frontend types and API client**

Modify `frontend/src/lib/portfolio-api.ts`:

```ts
export type RiskProfile = 'conservative' | 'balanced' | 'aggressive'

export type HoldingInput = {
  code: string
  amount: number
  cost_amount?: number
  yesterday_gain?: number
  holding_gain?: number
}
```

Add to `PortfolioListItem`, `Portfolio`, and `PortfolioInput`:

```ts
  cash_amount: number
  risk_profile: RiskProfile
```

Create `frontend/src/lib/recommendation-api.ts`:

```ts
import axios from 'axios'
import type { RiskProfile } from './portfolio-api'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 120_000,
})

export type RecommendationRunStatus = 'running' | 'completed' | 'failed' | 'executed'
export type RecommendationActionType = 'buy' | 'sell' | 'hold' | 'watch'

export type RecommendationTarget = {
  code: string
  name: string
  target_weight: number
  reason: string
  risk_note: string
  is_new: boolean
  validated: boolean
  warning?: string
}

export type RecommendationAction = {
  type: RecommendationActionType
  code: string
  name: string
  amount: number
  current_weight: number
  target_weight: number
  reason: string
  executable: boolean
  warning?: string
}

export type RecommendationRun = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: RecommendationRunStatus
  risk_profile: RiskProfile
  cash_amount: number
  total_asset_amount: number
  targets: RecommendationTarget[]
  actions: RecommendationAction[]
  report: string
  warnings: string[]
  created_at: string
  completed_at?: string
  executed_at?: string
  error_message: string
}

export type RecommendationRunSummary = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: RecommendationRunStatus
  risk_profile: RiskProfile
  total_asset_amount: number
  actions_count: number
  warnings_count: number
  created_at: string
  completed_at?: string
  executed_at?: string
  error_message: string
}

export async function generateRecommendation(portfolioId: string): Promise<{ id: string }> {
  return (await client.post<{ id: string }>(`/portfolios/${portfolioId}/recommendations`)).data
}

export async function listRecommendations(portfolioId: string, limit = 50): Promise<RecommendationRunSummary[]> {
  return (await client.get<RecommendationRunSummary[]>(`/portfolios/${portfolioId}/recommendations`, { params: { limit } })).data
}

export async function getRecommendationRun(id: string): Promise<RecommendationRun> {
  return (await client.get<RecommendationRun>(`/recommendation-runs/${id}`)).data
}

export async function executeRecommendation(id: string): Promise<void> {
  await client.post(`/recommendation-runs/${id}/execute`)
}
```

- [ ] **Step 3: Update portfolio form**

Modify `frontend/src/pages/PortfolioFormPage.tsx`:

```ts
type HoldingDraft = {
  code: string
  amount: string
  cost_amount: string
  yesterday_gain: string
  holding_gain: string
}
```

Change `toHoldingDrafts`:

```ts
function toHoldingDrafts(holdings: HoldingInput[]): HoldingDraft[] {
  return holdings.length
    ? holdings.map((h) => ({
        code: h.code,
        amount: String(h.amount),
        cost_amount: h.cost_amount ? String(h.cost_amount) : '',
        yesterday_gain: h.yesterday_gain ? String(h.yesterday_gain) : '',
        holding_gain: h.holding_gain ? String(h.holding_gain) : '',
      }))
    : [{ code: '', amount: '', cost_amount: '', yesterday_gain: '', holding_gain: '' }]
}
```

Extend `initial`:

```ts
initial: { name: string; description: string; cash_amount: string; risk_profile: Portfolio['risk_profile']; holdings: HoldingDraft[] }
```

Add state:

```ts
  const [cashAmount, setCashAmount] = useState(initial.cash_amount)
  const [riskProfile, setRiskProfile] = useState<Portfolio['risk_profile']>(initial.risk_profile)
```

Add parse helper inside mutation:

```ts
      const cash = Number(cashAmount || '0')
      if (!Number.isFinite(cash) || cash < 0) throw new Error('可用现金必须为非负数')
```

When building holdings:

```ts
        parsed.push({
          code,
          amount,
          cost_amount: Number(h.cost_amount || '0') || undefined,
          yesterday_gain: Number(h.yesterday_gain || '0') || undefined,
          holding_gain: Number(h.holding_gain || '0') || undefined,
        })
```

Change input:

```ts
      const input = { name: name.trim(), description: description.trim(), cash_amount: cash, risk_profile: riskProfile, holdings: parsed }
```

Add fields above screenshot import:

```tsx
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="cash">可用现金</Label>
              <Input id="cash" value={cashAmount} onChange={(e) => setCashAmount(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="risk">风险档位</Label>
              <select
                id="risk"
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                value={riskProfile}
                onChange={(e) => setRiskProfile(e.target.value as Portfolio['risk_profile'])}
              >
                <option value="conservative">保守</option>
                <option value="balanced">平衡</option>
                <option value="aggressive">进取</option>
              </select>
            </div>
          </div>
```

Change holding row to a responsive grid and add fields:

```tsx
              <div key={idx} className="grid grid-cols-1 gap-2 sm:grid-cols-[1.1fr_1fr_1fr_1fr_1fr_auto]">
                <Input placeholder="代码" value={h.code} onChange={(e) => updateHolding(idx, { code: e.target.value })} />
                <Input placeholder="金额" value={h.amount} onChange={(e) => updateHolding(idx, { amount: e.target.value })} />
                <Input placeholder="成本" value={h.cost_amount} onChange={(e) => updateHolding(idx, { cost_amount: e.target.value })} />
                <Input placeholder="昨日收益" value={h.yesterday_gain} onChange={(e) => updateHolding(idx, { yesterday_gain: e.target.value })} />
                <Input placeholder="持有收益" value={h.holding_gain} onChange={(e) => updateHolding(idx, { holding_gain: e.target.value })} />
                <Button type="button" variant="ghost" size="icon" onClick={() => setHoldings((hs) => hs.filter((_, i) => i !== idx))}>
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
```

Update empty holding additions:

```ts
{ code: '', amount: '', cost_amount: '', yesterday_gain: '', holding_gain: '' }
```

Update edit initial:

```ts
cash_amount: String(existing.cash_amount ?? 0),
risk_profile: existing.risk_profile ?? 'balanced',
```

Update new initial:

```ts
initial={{ name: '', description: '', cash_amount: '0', risk_profile: 'balanced', holdings: [{ code: '', amount: '', cost_amount: '', yesterday_gain: '', holding_gain: '' }] }}
```

- [ ] **Step 4: Run frontend focused tests and commit**

Run:

```bash
cd frontend
npm run test -- src/lib/recommendation-api.test.ts src/pages/PortfolioFormPage.test.tsx
npm run lint
```

Expected: PASS.

Commit:

```bash
git add frontend/src/lib/portfolio-api.ts frontend/src/lib/recommendation-api.ts frontend/src/lib/recommendation-api.test.ts frontend/src/pages/PortfolioFormPage.tsx frontend/src/pages/PortfolioFormPage.test.tsx
git commit -m "feat: add recommendation portfolio inputs"
```

---

### Task 8: Frontend Recommendation Tab

**Files:**
- Create: `frontend/src/components/RecommendationTab.tsx`
- Create: `frontend/src/components/RecommendationTab.test.tsx`
- Modify: `frontend/src/pages/PortfolioDetailPage.tsx`
- Modify: `frontend/src/pages/PortfolioDetailPage.test.tsx`

- [ ] **Step 1: Write failing component test**

Create `frontend/src/components/RecommendationTab.test.tsx`:

```tsx
import { describe, expect, it, vi, afterEach } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RecommendationTab } from './RecommendationTab'

vi.mock('@/lib/recommendation-api', () => ({
  listRecommendations: vi.fn().mockResolvedValue([{ id: 'r1', status: 'completed', actions_count: 2, warnings_count: 0, created_at: '2026-06-12T08:00:00Z', risk_profile: 'balanced', total_asset_amount: 1200 }]),
  getRecommendationRun: vi.fn().mockResolvedValue({
    id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200, total_asset_amount: 1200,
    actions: [
      { type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true },
      { type: 'sell', code: '110011', name: 'Fund A', amount: 100, current_weight: 0.8, target_weight: 0.5, reason: '降集中度', executable: true },
    ],
    targets: [], report: '报告', warnings: [], created_at: '2026-06-12T08:00:00Z', error_message: '',
  }),
  generateRecommendation: vi.fn().mockResolvedValue({ id: 'r2' }),
  executeRecommendation: vi.fn().mockResolvedValue(undefined),
}))

function renderTab() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <RecommendationTab portfolioId="p1" />
    </QueryClientProvider>,
  )
}

describe('RecommendationTab', () => {
  afterEach(() => cleanup())

  it('renders grouped actions and execute button', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.getByText('买入')).toBeInTheDocument()
    expect(screen.getByText('卖出')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '标记已执行' })).toBeInTheDocument()
  })

  it('generates a new recommendation', async () => {
    const user = userEvent.setup()
    renderTab()
    await user.click(screen.getByRole('button', { name: '生成今日建议' }))
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
  })
})
```

- [ ] **Step 2: Implement `RecommendationTab`**

Create `frontend/src/components/RecommendationTab.tsx`:

```tsx
import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import {
  executeRecommendation,
  generateRecommendation,
  getRecommendationRun,
  listRecommendations,
  type RecommendationAction,
  type RecommendationActionType,
} from '@/lib/recommendation-api'

const ACTION_LABEL: Record<RecommendationActionType, string> = {
  buy: '买入',
  sell: '卖出',
  hold: '持有',
  watch: '观察',
}

export function RecommendationTab({ portfolioId }: { portfolioId: string }) {
  const queryClient = useQueryClient()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const list = useQuery({ queryKey: ['recommendations', portfolioId], queryFn: () => listRecommendations(portfolioId) })
  const activeId = selectedId ?? list.data?.[0]?.id
  const detail = useQuery({ queryKey: ['recommendation-run', activeId], queryFn: () => getRecommendationRun(activeId!), enabled: !!activeId })

  const generate = useMutation({
    mutationFn: () => generateRecommendation(portfolioId),
    onSuccess: (res) => {
      toast.success('调仓建议已生成')
      setSelectedId(res.id)
      queryClient.invalidateQueries({ queryKey: ['recommendations', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendation-run', res.id] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '生成失败'),
  })

  const execute = useMutation({
    mutationFn: (id: string) => executeRecommendation(id),
    onSuccess: () => {
      toast.success('已按建议更新组合')
      queryClient.invalidateQueries({ queryKey: ['portfolio', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendations', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendation-run', activeId] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '执行失败'),
  })

  const grouped = useMemo(() => groupActions(detail.data?.actions ?? []), [detail.data?.actions])

  if (list.isLoading) return <Skeleton className="h-40 w-full" />
  if (list.isError) return <ErrorState onRetry={() => list.refetch()} />

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="text-sm text-muted-foreground">
          {detail.data ? `总资产 ¥${detail.data.total_asset_amount.toLocaleString()} · 现金 ¥${detail.data.cash_amount.toLocaleString()} · ${detail.data.risk_profile}` : '暂无最新建议'}
        </div>
        <Button onClick={() => generate.mutate()} disabled={generate.isPending}>{generate.isPending ? '生成中…' : '生成今日建议'}</Button>
      </div>

      {list.data?.length === 0 ? (
        <EmptyState title="暂无调仓建议" hint="生成一次建议后会在这里展示买入、卖出、持有和观察项" />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[260px_1fr]">
          <Card>
            <CardHeader><CardTitle className="text-base">历史建议</CardTitle></CardHeader>
            <CardContent className="space-y-2">
              {list.data?.map((run) => (
                <button
                  key={run.id}
                  type="button"
                  className={`block w-full rounded-md border px-3 py-2 text-left text-sm ${activeId === run.id ? 'border-primary bg-primary/5' : 'border-border'}`}
                  onClick={() => setSelectedId(run.id)}
                >
                  <div>{new Date(run.created_at).toLocaleString()}</div>
                  <div className="text-xs text-muted-foreground">{run.status} · {run.actions_count} 个动作</div>
                </button>
              ))}
            </CardContent>
          </Card>

          <div className="space-y-4">
            {detail.isLoading ? <Skeleton className="h-48 w-full" /> : null}
            {detail.isError ? <ErrorState onRetry={() => detail.refetch()} /> : null}
            {detail.data ? (
              <>
                {detail.data.status === 'completed' ? (
                  <Button variant="outline" onClick={() => execute.mutate(detail.data.id)} disabled={execute.isPending}>
                    标记已执行
                  </Button>
                ) : null}
                {(['buy', 'sell', 'hold', 'watch'] as RecommendationActionType[]).map((type) => (
                  <ActionGroup key={type} type={type} actions={grouped[type]} />
                ))}
                {detail.data.warnings.length > 0 ? (
                  <Card><CardHeader><CardTitle className="text-base">Warnings</CardTitle></CardHeader><CardContent className="space-y-1 text-sm text-muted-foreground">{detail.data.warnings.map((w) => <p key={w}>{w}</p>)}</CardContent></Card>
                ) : null}
              </>
            ) : null}
          </div>
        </div>
      )}
    </div>
  )
}

function groupActions(actions: RecommendationAction[]): Record<RecommendationActionType, RecommendationAction[]> {
  return {
    buy: actions.filter((a) => a.type === 'buy'),
    sell: actions.filter((a) => a.type === 'sell'),
    hold: actions.filter((a) => a.type === 'hold'),
    watch: actions.filter((a) => a.type === 'watch'),
  }
}

function ActionGroup({ type, actions }: { type: RecommendationActionType; actions: RecommendationAction[] }) {
  if (actions.length === 0) return null
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">{ACTION_LABEL[type]}</CardTitle></CardHeader>
      <CardContent className="space-y-2">
        {actions.map((action) => (
          <div key={`${action.type}-${action.code}`} className="grid grid-cols-1 gap-1 border-b border-border pb-2 text-sm md:grid-cols-[120px_1fr_120px]">
            <div className="font-medium">{action.name || action.code}<div className="text-xs text-muted-foreground">{action.code}</div></div>
            <div className="text-muted-foreground">{action.reason}{action.warning ? ` · ${action.warning}` : ''}</div>
            <div className="text-right">¥{action.amount.toLocaleString()}<div className="text-xs text-muted-foreground">{(action.current_weight * 100).toFixed(1)}% → {(action.target_weight * 100).toFixed(1)}%</div></div>
          </div>
        ))}
      </CardContent>
    </Card>
  )
}
```

- [ ] **Step 3: Add tab to portfolio detail**

Modify `frontend/src/pages/PortfolioDetailPage.tsx`:

```ts
import { RecommendationTab } from '@/components/RecommendationTab'
```

Change tabs:

```ts
const TABS = ['overview', 'recommendations', 'performance', 'alerts', 'history'] as const
const TAB_LABEL: Record<TabKey, string> = { overview: '概览/持仓', recommendations: '调仓建议', performance: '绩效', alerts: '告警', history: '历史' }
```

Add content:

```tsx
        <TabsContent value="recommendations">{tab === 'recommendations' && <RecommendationTab portfolioId={id!} />}</TabsContent>
```

- [ ] **Step 4: Update detail tests and commit**

Modify `frontend/src/pages/PortfolioDetailPage.test.tsx` mocks:

```ts
vi.mock('@/components/RecommendationTab', () => ({ RecommendationTab: () => <div>调仓建议内容</div> }))
```

Add test:

```tsx
  it('honors ?tab=recommendations from the URL', async () => {
    renderAt('/portfolios/p1?tab=recommendations')
    await waitFor(() => expect(screen.getByRole('tab', { name: '调仓建议' })).toHaveAttribute('data-state', 'active'))
    expect(screen.getByText('调仓建议内容')).toBeInTheDocument()
  })
```

Run:

```bash
cd frontend
npm run test -- src/components/RecommendationTab.test.tsx src/pages/PortfolioDetailPage.test.tsx
npm run lint
```

Expected: PASS.

Commit:

```bash
git add frontend/src/components/RecommendationTab.tsx frontend/src/components/RecommendationTab.test.tsx frontend/src/pages/PortfolioDetailPage.tsx frontend/src/pages/PortfolioDetailPage.test.tsx
git commit -m "feat: add recommendation workbench"
```

---

### Task 9: Recommendation Scheduling UI And Documentation

**Files:**
- Modify: `frontend/src/lib/schedule-api.ts`
- Modify: `frontend/src/lib/schedule-api.test.ts`
- Modify: `frontend/src/pages/ScheduleFormPage.tsx`
- Create: `frontend/src/pages/ScheduleFormPage.test.tsx`
- Modify: `frontend/src/pages/SchedulesPage.test.tsx`
- Modify: `README.md`

- [ ] **Step 1: Update schedule API types and tests**

Modify `frontend/src/lib/schedule-api.ts`:

```ts
export type JobKind = 'run_portfolio_analysis' | 'evaluate_alerts' | 'generate_report' | 'generate_recommendation'
```

Add label:

```ts
  generate_recommendation: '生成调仓建议',
```

Change payload type:

```ts
  payload: { portfolio_id?: string; template_id?: string } | Record<string, unknown>
```

Modify `frontend/src/lib/schedule-api.test.ts` expected job kind unions or labels to include `generate_recommendation`.

- [ ] **Step 2: Update schedule form behavior**

Modify `frontend/src/pages/ScheduleFormPage.tsx` to treat only `generate_report` as template-based. The current code already sends `{ portfolio_id }` for all other job kinds, so no branching change is needed after adding the new label.

Create `frontend/src/pages/ScheduleFormPage.test.tsx`:

```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { ScheduleFormPage } from './ScheduleFormPage'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn().mockResolvedValue([{ id: 'p1', name: '核心组合', holdings_count: 1, description: '', created_at: 0, updated_at: 0 }]),
}))
vi.mock('@/lib/report-api', () => ({ listTemplates: vi.fn().mockResolvedValue([]) }))
vi.mock('@/lib/schedule-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/schedule-api')>()
  return {
    ...actual,
    createSchedule: vi.fn().mockResolvedValue({ id: 's1' }),
    getSchedule: vi.fn(),
    updateSchedule: vi.fn(),
  }
})

import { createSchedule } from '@/lib/schedule-api'

function renderForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/schedules/new']}>
        <Routes><Route path="/schedules/new" element={<ScheduleFormPage />} /></Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ScheduleFormPage', () => {
  afterEach(() => cleanup())

  it('creates generate_recommendation schedules with portfolio payload', async () => {
    const user = userEvent.setup()
    renderForm()
    await user.type(screen.getByLabelText('名称'), '每日调仓')
    await user.selectOptions(screen.getByLabelText('任务类型'), 'generate_recommendation')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    await user.selectOptions(screen.getByLabelText('目标组合'), 'p1')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createSchedule).toHaveBeenCalledWith(expect.objectContaining({
      name: '每日调仓',
      kind: 'generate_recommendation',
      payload: { portfolio_id: 'p1' },
    })))
  })
})
```

- [ ] **Step 3: Update README**

Add a section after “绩效与仪表盘 (Phase 4)” or before “报表系统 (Phase 5)”:

```md
## 调仓建议

- 支持为组合配置可用现金和风险档位（保守 / 平衡 / 进取）。
- 系统可手动或定时生成基金/ETF 调仓建议，输出目标仓位、买入、卖出、持有和观察项。
- AI 只生成目标仓位和理由；后端按现金、最小交易金额、单标的上限和单日最大调仓比例计算可执行金额。
- 可将建议标记为已执行，系统会按金额近似更新本地组合和现金。
- 不接券商真实下单，不做份额级成交、费用或税费模拟；输出仅供研究参考，不构成投资建议。
```

- [ ] **Step 4: Run frontend tests and commit**

Run:

```bash
cd frontend
npm run test -- src/lib/schedule-api.test.ts src/pages/ScheduleFormPage.test.tsx src/pages/SchedulesPage.test.tsx
npm run lint
```

Expected: PASS.

Commit:

```bash
git add frontend/src/lib/schedule-api.ts frontend/src/lib/schedule-api.test.ts frontend/src/pages/ScheduleFormPage.tsx frontend/src/pages/ScheduleFormPage.test.tsx frontend/src/pages/SchedulesPage.test.tsx README.md
git commit -m "feat: schedule recommendation jobs"
```

---

### Task 10: Full Verification

**Files:**
- No code files unless verification exposes defects.

- [ ] **Step 1: Run backend test suite**

Run:

```bash
cd backend
go test ./...
```

Expected: PASS.

- [ ] **Step 2: Run frontend test suite**

Run:

```bash
cd frontend
npm run test
```

Expected: PASS.

- [ ] **Step 3: Run frontend lint and build**

Run:

```bash
cd frontend
npm run lint
npm run build
```

Expected: PASS.

- [ ] **Step 4: Manual smoke through local app**

Run:

```bash
./start.sh
```

Expected:

- Backend health responds at `http://localhost:8000/api/health`.
- Frontend is available at `http://localhost:5173`.
- A portfolio can be created with cash amount and risk profile.
- The portfolio detail page shows the “调仓建议” tab.
- With valid AI settings, clicking “生成今日建议” creates a recommendation run.
- A completed recommendation can be marked executed and the portfolio cash/holdings update.
- A `generate_recommendation` schedule can be created.

- [ ] **Step 5: Commit verification fixes or finish**

If verification required fixes, return to the task that owns the broken area, apply the smallest fix, rerun that task's focused tests, then use that task's commit command with its explicit file list.

If no fixes were required, do not create an empty commit.

Run this status check before reporting completion:

```bash
git status --short
```

---

## Self-Review Checklist

Spec coverage:

- Target weights and buy/sell amounts are covered by Tasks 1, 5, and 8.
- Cash and risk profile inputs are covered by Tasks 2 and 7.
- AI-recommended new fund/ETF targets with backend validation are covered by Tasks 4 and 5.
- Manual generation, history, detail, and execution are covered by Tasks 5, 6, and 8.
- Scheduled generation is covered by Tasks 1, 6, and 9.
- Amount-based execution without broker integration is covered by Tasks 5 and 9.
- Tests and full verification are covered in every task and Task 10.

Implementation constraints:

- Methods with more than three non-context parameters use args structs.
- New response resources use `id`; database columns use resource-prefixed names such as `recommendation_run_id`.
- The plan follows existing domain/application/infrastructure/interfaces/http/frontend boundaries.
- Each commit command stages explicit file paths to avoid unrelated dirty worktree changes.
