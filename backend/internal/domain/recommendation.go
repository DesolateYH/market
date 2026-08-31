package domain

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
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
	// MaxNewSectorWeight caps the combined weight of targets in sectors the
	// portfolio has never held, as a 0-1 fraction. Exploring is worth doing;
	// betting the portfolio on a sector nobody has looked at before is not.
	MaxNewSectorWeight float64 `json:"max_new_sector_weight"`
	// ChaseTrimPct and ChaseBlockPct are today's gain — in percent, matching
	// AssetQuote.TodayChangePct rather than the 0-1 weights above — at which a
	// buy gets cut down and at which it stops being a buy at all.
	ChaseTrimPct  float64 `json:"chase_trim_pct"`
	ChaseBlockPct float64 `json:"chase_block_pct"`
	// ChaseTrimRatio is what a buy in the warning band is multiplied by (0-1).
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
	// IsNewSector marks a target that opens exposure to a sector the portfolio
	// had none of. Swapping one semiconductor fund for another is new (IsNew)
	// but not new-sector, and must not eat the exploration budget.
	IsNewSector bool   `json:"is_new_sector"`
	Validated   bool   `json:"validated"`
	Warning     string `json:"warning,omitempty"`
	// Confidence is how sure the model is about this target, 0-100.
	//
	// A pointer because absent and zero are different claims. Every target
	// written before this field existed has no confidence at all, and a zero
	// would put a sentence in the model's mouth — "no conviction whatsoever" —
	// that it never said.
	Confidence *int `json:"confidence,omitempty"`
	// EntryNav is the cumulative net value when this target was set, and
	// EntryNavDate the trading day that value belongs to.
	//
	// Cumulative rather than unit net value: unit net value drops by the dividend
	// on a distribution date, so a return computed from it reads a payout as a
	// loss.
	//
	// Recorded at write time because this is the only moment it exists — the quote
	// snapshot goes out of scope with the run, and there is no way to recover the
	// number afterwards. Nothing reads these yet; the settlement that will is a
	// later change. A target written without them can never be evaluated, so
	// waiting costs permanently and writing them costs two columns.
	EntryNav     *float64 `json:"entry_nav,omitempty"`
	EntryNavDate string   `json:"entry_nav_date,omitempty"`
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
	// NewSectorCandidates are pre-screened real funds in sectors the portfolio
	// does not hold. Empty means no exploration happened this run, and the
	// prompt forbids the model from inventing codes to fill the gap.
	NewSectorCandidates []SectorCandidateGroup `json:"new_sector_candidates,omitempty"`
	// IndustryMix is where the book's money already sits by industry, funds seen
	// through. Nil means it could not be worked out, and the prompt then forbids
	// reasoning about sector concentration rather than letting the model infer it
	// from fund names.
	IndustryMix *IndustryMix `json:"industry_mix,omitempty"`
	// Ledger is what the book already did: cost position per code and money
	// already taken off the table. Nil means no trades were recorded, and the
	// prompt then forbids reasoning about trading history rather than letting the
	// model narrate one to justify a target weight.
	Ledger *LedgerBasis `json:"ledger,omitempty"`
	// TrackRecord is how this account's earlier rebalance advice was settled by
	// the prices that followed. Nil means there is not yet enough of one to act
	// on, and the prompt then forbids mentioning it — an empty record would read
	// as "you have never been right".
	//
	// It calibrates one field, the confidence, and the prompt says so explicitly:
	// it is a fact about the model's own judgement, not about any fund, so it may
	// never be cited as a reason to hold or drop a position.
	TrackRecord *RebalanceTrackRecord `json:"track_record,omitempty"`
}

// SectorCandidateGroup is one uncovered industry the system pre-screened for
// this run, with real scored candidates. The AI may pick from these; when the
// list is absent it may not invent codes to fill the gap.
type SectorCandidateGroup struct {
	IndustryKey   string                      `json:"industry_key"`
	IndustryLabel string                      `json:"industry_label"`
	PickReason    string                      `json:"pick_reason"`
	Candidates    []IndustryCurationCandidate `json:"candidates"`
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
	// TodayChangePct maps a code to today's move in percent. A missing key means
	// the market source reported no move for today — not a flat day. The chase
	// guard has to tell those apart, so this is a lookup rather than a field
	// defaulting to 0.
	TodayChangePct map[string]float64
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
	targets, cappedNewSector := capNewSectorWeight(targets, rules)
	if cappedNewSector {
		warnings = append(warnings, fmt.Sprintf("新领域标的合计仓位已按探索上限 %.0f%% 缩放", rules.MaxNewSectorWeight*100))
	}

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
		actions = append(actions, actionForDelta(position, target, total))
	}
	for _, code := range order {
		if _, ok := targeted[code]; ok {
			continue
		}
		position := current[code]
		target := RecommendationTarget{Code: code, Name: position.Name, TargetWeight: 0, Reason: "不在目标仓位中", Validated: true}
		actions = append(actions, actionForDelta(position, target, total))
	}

	// The minimum-trade floor is applied three times, because three later steps
	// can push an amount back under it. Settling the dust first also keeps it
	// out of the turnover and cash ratios, so a handful of ¥50 tails cannot
	// crowd out a trade that is worth making.
	actions, tooSmall := enforceMinTradeAmount(actions, current, rules.MinTradeAmount)

	actions, chaseWarnings := applyChaseGuard(actions, args.TodayChangePct, rules)
	warnings = append(warnings, chaseWarnings...)
	actions, turnoverScaling := scaleTurnover(actions, total*rules.MaxDailyTurnoverWeight)
	if turnoverScaling.applied {
		warnings = append(warnings, fmt.Sprintf("买卖合计 %s 元超过单日最大调仓比例 %.0f%%（上限 %s 元），已按 %.0f%% 等比缩放",
			moneyText(turnoverScaling.before), rules.MaxDailyTurnoverWeight*100,
			moneyText(turnoverScaling.limit), turnoverScaling.ratio*100))
	}
	// Before the cash pass, not after: a sell dropped here is a sell that will
	// not happen, and leaving it in would let the buys below be funded by money
	// that never arrives.
	actions, afterTurnover := enforceMinTradeAmount(actions, current, rules.MinTradeAmount)
	actions, cashScaling := scaleBuysToCash(actions, args.CashAmount)
	if cashScaling.applied {
		warnings = append(warnings, fmt.Sprintf("买入合计 %s 元超过可用资金 %s 元（现金 %s + 本次可卖出 %s），已按 %.0f%% 等比缩放",
			moneyText(cashScaling.before), moneyText(cashScaling.limit),
			moneyText(args.CashAmount), moneyText(cashScaling.limit-args.CashAmount), cashScaling.ratio*100))
	}
	actions, afterCash := enforceMinTradeAmount(actions, current, rules.MinTradeAmount)

	tooSmall = append(tooSmall, afterTurnover...)
	tooSmall = append(tooSmall, afterCash...)
	if len(tooSmall) > 0 {
		warnings = append(warnings, fmt.Sprintf("%d 个标的的调整额低于最小交易金额 %s 元，未列入本次交易：%s",
			len(tooSmall), moneyText(rules.MinTradeAmount), codePreview(tooSmall)))
	}
	return actions, warnings
}

// minTradeCodePreview caps how many codes the run-level warning spells out. The
// count is stated before the list, so a trimmed tail cannot be read as the
// whole set.
const minTradeCodePreview = 10

func codePreview(codes []string) string {
	if len(codes) <= minTradeCodePreview {
		return strings.Join(codes, "、")
	}
	return strings.Join(codes[:minTradeCodePreview], "、") + " 等"
}

// moneyText writes an amount without the trailing zeroes %.2f would add, so the
// ¥100 floor reads as "100" rather than "100.00".
func moneyText(value float64) string {
	return strconv.FormatFloat(roundMoney(value), 'f', -1, 64)
}

// enforceMinTradeAmount rewrites every buy/sell whose amount is under the
// minimum. The chase guard already re-checks the floor against the amount it
// trimmed; turnover and cash scaling did not, and both multiply every trade by
// the same ratio — so a ¥1,000 buy scaled by 0.05 shipped as an executable ¥50,
// under the very floor that would have suppressed it before scaling. Cash
// scaling can go further: with no cash and no surviving sells the ratio is 0,
// and the row kept Type=buy with Amount=0, putting "买入 ETF C ¥0.00" into the
// trade list pasted into a brokerage app and counting it in the "will execute N
// buys" confirmation.
//
// Returns the codes it suppressed so the caller can say so once at run level.
// The row itself moves into 持有/观察, where nothing would otherwise distinguish
// "the AI wanted this left alone" from "the AI wanted it moved and we overruled
// that".
func enforceMinTradeAmount(actions []RecommendationAction, current map[string]CurrentPosition, minAmount float64) ([]RecommendationAction, []string) {
	suppressed := []string{}
	for i := range actions {
		action := actions[i]
		if !action.Executable {
			continue
		}
		if action.Type != RecommendationActionBuy && action.Type != RecommendationActionSell {
			continue
		}
		if action.Amount >= minAmount {
			continue
		}
		actions[i] = suppressSmallTrade(action, current[action.Code].Amount > 0, minAmount)
		suppressed = append(suppressed, action.Code)
	}
	return actions, suppressed
}

// suppressSmallTrade turns a trade not worth making into the state that
// describes what will actually happen. A position the account holds stays
// held; a target it never bought becomes a watch item — "持有" for something
// owned in zero amount claims a position that does not exist, and watch is the
// group whose amount column reads 暂不建仓 rather than 无需调整.
func suppressSmallTrade(action RecommendationAction, held bool, minAmount float64) RecommendationAction {
	intended := action.Amount
	action.Type = RecommendationActionHold
	if !held {
		action.Type = RecommendationActionWatch
	}
	action.Amount = 0
	action.Executable = false
	action.Warning = joinRecommendationWarnings(action.Warning,
		fmt.Sprintf("调整额 %s 元低于最小交易金额 %s 元，本次不交易", moneyText(intended), moneyText(minAmount)))
	return action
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
			// Naming the weight that was asked for as well as the limit: a 2%
			// haircut and a 20% one read identically otherwise.
			warnings = append(warnings, fmt.Sprintf("%s 目标仓位 %.1f%% 已按单标的上限 %.0f%% 截断",
				target.Code, target.TargetWeight*100, rules.MaxAssetWeight*100))
			target.TargetWeight = rules.MaxAssetWeight
		}
		sum += target.TargetWeight
		out = append(out, target)
	}
	if sum > maxInvestWeight && sum > 0 {
		ratio := maxInvestWeight / sum
		for i := range out {
			out[i].TargetWeight *= ratio
		}
		warnings = append(warnings, fmt.Sprintf("目标仓位合计 %.1f%% 超过可投上限（最低现金比例 %.0f%%），已等比缩放到 %.1f%%",
			sum*100, rules.MinCashWeight*100, maxInvestWeight*100))
	}
	return out, warnings
}

// capNewSectorWeight scales the combined weight of new-sector targets down to
// the risk profile's exploration budget. Everything else keeps its weight — an
// over-eager exploration must not shrink the positions that are already working.
func capNewSectorWeight(targets []RecommendationTarget, rules RiskRules) ([]RecommendationTarget, bool) {
	if rules.MaxNewSectorWeight <= 0 {
		return targets, false
	}
	var sum float64
	for _, target := range targets {
		if target.IsNewSector {
			sum += target.TargetWeight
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

func actionForDelta(position CurrentPosition, target RecommendationTarget, total float64) RecommendationAction {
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
	// Target already met to the cent: a genuine hold, nothing intended and so
	// nothing overruled. Every other delta becomes a trade here, and
	// enforceMinTradeAmount decides whether it is worth making — the same pass
	// that re-checks the scaled amounts, so the rule lives in one place.
	if roundMoney(math.Abs(delta)) == 0 {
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

// amountScaling is what an equal-ratio pass did, so the caller can say it in a
// sentence rather than announcing that something happened.
type amountScaling struct {
	applied bool
	before  float64
	limit   float64
	ratio   float64
}

func scaleTurnover(actions []RecommendationAction, maxTurnover float64) ([]RecommendationAction, amountScaling) {
	if maxTurnover <= 0 {
		return actions, amountScaling{}
	}
	var turnover float64
	for _, action := range actions {
		if action.Executable && (action.Type == RecommendationActionBuy || action.Type == RecommendationActionSell) {
			turnover += action.Amount
		}
	}
	if turnover <= maxTurnover || turnover == 0 {
		return actions, amountScaling{}
	}
	ratio := maxTurnover / turnover
	for i := range actions {
		if actions[i].Executable && (actions[i].Type == RecommendationActionBuy || actions[i].Type == RecommendationActionSell) {
			actions[i].Amount = scaleActionAmount(&actions[i], ratio, "单日调仓上限")
		}
	}
	return actions, amountScaling{applied: true, before: turnover, limit: maxTurnover, ratio: ratio}
}

func scaleBuysToCash(actions []RecommendationAction, cashAmount float64) ([]RecommendationAction, amountScaling) {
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
		return actions, amountScaling{}
	}
	ratio := available / buys
	for i := range actions {
		if actions[i].Executable && actions[i].Type == RecommendationActionBuy {
			actions[i].Amount = scaleActionAmount(&actions[i], ratio, "可用资金")
		}
	}
	return actions, amountScaling{applied: true, before: buys, limit: available, ratio: ratio}
}

// scaleActionAmount rewrites one amount and records what it was. The row is
// where the user reads the number, and a ¥1,000 buy shown as ¥228 with nothing
// beside it reads as the figure the AI asked for.
func scaleActionAmount(action *RecommendationAction, ratio float64, because string) float64 {
	original := action.Amount
	action.Warning = joinRecommendationWarnings(action.Warning,
		fmt.Sprintf("原为 %s 元，按%s缩放为 %.0f%%", moneyText(original), because, ratio*100))
	return roundMoney(original * ratio)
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
