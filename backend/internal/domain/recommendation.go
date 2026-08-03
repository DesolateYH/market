package domain

import (
	"errors"
	"fmt"
	"math"
	"time"
)

var ErrInvalidRecommendation = errors.New("调仓建议无效")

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
	MinCashWeight          float64 `json:"min_cash_weight"`
	MaxAssetWeight         float64 `json:"max_asset_weight"`
	MaxDailyTurnoverWeight float64 `json:"max_daily_turnover_weight"`
	MinTradeAmount         float64 `json:"min_trade_amount"`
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
	Portfolio Portfolio         `json:"portfolio"`
	Quotes    []AnalyzedHolding `json:"quotes"`
	Rules     RiskRules         `json:"rules"`
	// Sources has never been populated by any caller; kept for wire
	// compatibility of persisted inputs, not referenced by the prompt anymore.
	Sources []SourceResult `json:"sources"`
	// MarketContext carries the day's sector money flows when available; nil
	// means "no 资金面 evidence this run" and the prompt forbids inventing it.
	MarketContext *MarketContext `json:"market_context,omitempty"`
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
				Type:         RecommendationActionWatch,
				Code:         code,
				Name:         target.Name,
				TargetWeight: target.TargetWeight,
				Reason:       target.Reason,
				Executable:   false,
				Warning:      target.Warning,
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
		Type:          RecommendationActionHold,
		Code:          target.Code,
		Name:          firstRecommendationName(target.Name, position.Name, target.Code),
		CurrentWeight: currentWeight,
		TargetWeight:  target.TargetWeight,
		Reason:        target.Reason,
		Executable:    false,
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
