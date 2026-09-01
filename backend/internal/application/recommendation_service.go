package application

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

var ErrRecommendationConflict = errors.New("这份建议的状态已变化，无法继续执行")

type RecommendationRepo interface {
	Create(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy) (string, error)
	Complete(ctx context.Context, id string, result domain.RecommendationRun) error
	Fail(ctx context.Context, id string, message string) error
	Get(ctx context.Context, userID, id string) (domain.RecommendationRun, error)
	ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]repository.RecommendationRunSummary, error)
	MarkExecuted(ctx context.Context, userID, id string, portfolio domain.Portfolio) error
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
	Flows      MarketContextProvider // optional
	// IndexCloses is the broad-market daily close series behind the position
	// block of market_context. Optional: without it the prompt is told the market
	// position signal is missing rather than left to infer one from sector flows.
	IndexCloses IndexCloseSource // optional
	Explorer    *SectorExplorer  // optional
	Now         func() time.Time
	Names       HoldingNameResolver
	IndustryMix RecommendationIndustryMix // optional
	// Trades is the book's own ledger, so the rebalance knows the cost position
	// and what has already been taken off the table. Optional: without it the
	// prompt forbids reasoning about trading history.
	Trades RecommendationTrades // optional
	// TrackRecord is how the account's earlier advice actually turned out, so the
	// model can calibrate the confidence it puts on this round's targets.
	// Optional: without it the prompt forbids mentioning any track record.
	TrackRecord RecommendationTrackRecord // optional
}

// RecommendationTrackRecord settles this account's earlier rebalance advice
// (application.RebalanceScoreService).
//
// Its own narrow interface rather than a dependency on the concrete service:
// the settlement walks net value histories upstream, and every fake in the
// rebalance tests would otherwise have to grow one.
type RecommendationTrackRecord interface {
	TrackRecord(ctx context.Context, userID string) (*domain.RebalanceTrackRecord, error)
}

// RecommendationTrades reads one book's ledger (repository.TradeRepository).
type RecommendationTrades interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error)
}

type RecommendationService struct {
	portfolios  PortfolioRepo
	runs        RecommendationRepo
	config      ConfigSource
	ai          RecommendationAI
	validator   FundETFValidator
	quotes      RecommendationQuoteProvider
	flows       MarketContextProvider
	indexCloses IndexCloseSource
	explorer    *SectorExplorer
	now         func() time.Time
	names       HoldingNameResolver
	industryMix RecommendationIndustryMix
	trades      RecommendationTrades
	trackRecord RecommendationTrackRecord
}

// RecommendationIndustryMix files a book's holdings into industries. Optional:
// without it the prompt forbids reasoning about sector concentration rather than
// letting the model infer it from fund names.
type RecommendationIndustryMix interface {
	MixForHoldings(ctx context.Context, holdings []domain.Holding) domain.IndustryMix
}

func NewRecommendationService(args RecommendationServiceArgs) *RecommendationService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &RecommendationService{
		portfolios:  args.Portfolios,
		runs:        args.Runs,
		config:      args.Config,
		ai:          args.AI,
		validator:   args.Validator,
		quotes:      args.Quotes,
		flows:       args.Flows,
		indexCloses: args.IndexCloses,
		explorer:    args.Explorer,
		now:         now,
		names:       args.Names,
		industryMix: args.IndustryMix,
		trades:      args.Trades,
		trackRecord: args.TrackRecord,
	}
}

type GenerateRecommendationArgs struct {
	PortfolioID string
	TriggeredBy domain.TriggeredBy
}

func (s *RecommendationService) Generate(ctx context.Context, userID string, args GenerateRecommendationArgs) (string, error) {
	if args.TriggeredBy == "" {
		args.TriggeredBy = domain.TriggeredByManual
	}
	portfolio, err := s.portfolios.Get(ctx, userID, args.PortfolioID)
	if err != nil {
		return "", err
	}
	if len(portfolio.Holdings) == 0 && portfolio.CashAmount <= 0 {
		return "", fmt.Errorf("%w：组合既没有持仓也没有现金", domain.ErrInvalidPortfolio)
	}
	if !portfolio.RiskProfile.Valid() {
		return "", fmt.Errorf("%w：风险档位无效", domain.ErrInvalidPortfolio)
	}
	aiConfig, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return "", err
	}
	if err := aiConfig.Validate(); err != nil {
		return "", err
	}
	runID, err := s.runs.Create(ctx, userID, portfolio.ID, args.TriggeredBy)
	if err != nil {
		return "", err
	}
	result, err := s.buildRecommendation(ctx, userID, portfolio, args.TriggeredBy, aiConfig)
	if err != nil {
		cleanupCtx, cancelCleanup := cleanupContext(ctx)
		failErr := s.runs.Fail(cleanupCtx, runID, err.Error())
		cancelCleanup()
		if failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}
	if err := s.runs.Complete(ctx, runID, result); err != nil {
		// Without this the row stays 'running' forever and the 调仓建议 page
		// shows a permanently-spinning run.
		cleanupCtx, cancelCleanup := cleanupContext(ctx)
		failErr := s.runs.Fail(cleanupCtx, runID, err.Error())
		cancelCleanup()
		if failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}
	return runID, nil
}

func (s *RecommendationService) ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]repository.RecommendationRunSummary, error) {
	return s.runs.ListByPortfolio(ctx, userID, portfolioID, limit)
}

func (s *RecommendationService) Get(ctx context.Context, userID, id string) (domain.RecommendationRun, error) {
	return s.runs.Get(ctx, userID, id)
}

func (s *RecommendationService) Execute(ctx context.Context, userID, id string) error {
	run, err := s.runs.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if run.Status != domain.RecommendationRunCompleted || run.ExecutedAt != nil {
		return ErrRecommendationConflict
	}
	portfolio, err := s.portfolios.Get(ctx, userID, run.PortfolioID)
	if err != nil {
		return err
	}
	updated, err := applyRecommendationActions(portfolio, run.Actions)
	if err != nil {
		return err
	}
	updated.Holdings = fillMissingHoldingNames(ctx, s.names, updated.Holdings)
	if err := s.runs.MarkExecuted(ctx, userID, id, updated); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return ErrRecommendationConflict
		}
		return err
	}
	return nil
}

func (s *RecommendationService) buildRecommendation(ctx context.Context, userID string, portfolio domain.Portfolio, trigger domain.TriggeredBy, aiConfig domain.AIConfig) (domain.RecommendationRun, error) {
	rules := domain.RulesForRiskProfile(portfolio.RiskProfile)
	quotes := make([]domain.AnalyzedHolding, 0, len(portfolio.Holdings))
	positions := make([]domain.CurrentPosition, 0, len(portfolio.Holdings))
	// Keyed by code so a missing entry stays distinguishable from a flat day —
	// see ComputeRecommendationActionsArgs.TodayChangePct.
	todayChange := map[string]float64{}
	total := portfolio.CashAmount
	for _, holding := range portfolio.Holdings {
		quote := domain.AssetQuote{Code: holding.Code, Name: holding.Code}
		if s.quotes != nil {
			got, err := s.quotes.Quote(ctx, holding.Code, aiConfig.TushareToken)
			if err == nil {
				quote = got
			}
		}
		analyzed := domain.AnalyzedHolding{Code: holding.Code, Amount: holding.Amount, Quote: quote}
		if pct, ok := quote.TodayChangePct(s.now()); ok {
			analyzed.TodayChangePct = &pct
			todayChange[domain.NormalizeCode(holding.Code)] = pct
		}
		quotes = append(quotes, analyzed)
		positions = append(positions, domain.CurrentPosition{Code: holding.Code, Name: quote.Name, Amount: holding.Amount})
		total += holding.Amount
	}
	marketContext, contextWarnings := loadMarketContext(ctx, s.flows, s.indexCloses)
	sectorGroups, exploreWarnings := s.explorer.Explore(ctx, positions, marketContext, aiConfig)
	for _, group := range sectorGroups {
		for _, candidate := range group.Candidates {
			if candidate.TodayChangePct != nil {
				todayChange[domain.NormalizeCode(candidate.Code)] = *candidate.TodayChangePct
			}
		}
	}
	input := domain.RecommendationInput{
		Portfolio: portfolio, Quotes: quotes, Rules: rules,
		MarketContext: marketContext, NewSectorCandidates: sectorGroups,
	}
	// Where the money already sits, so the rebalance does not pile into a sector
	// the book is already concentrated in. Optional: without it the prompt
	// forbids reasoning about concentration rather than letting the model guess.
	if s.industryMix != nil {
		if mix := s.industryMix.MixForHoldings(ctx, portfolio.Holdings); len(mix.Slices) > 0 {
			input.IndustryMix = &mix
		}
	}
	// What the book already did: the cost position per code, and what has already
	// been taken off the table. Best-effort — a read that fails leaves the prompt
	// forbidding any claim about trading history, which is the safe state.
	if s.trades != nil {
		if trades, err := s.trades.ListByPortfolio(ctx, userID, portfolio.ID); err != nil {
			log.Printf("recommendation: ledger for %s: %v", portfolio.ID, err)
		} else if len(trades) > 0 {
			basis := domain.BuildLedgerBasis(chronological(trades))
			input.Ledger = &basis
		}
	}
	// How the account's earlier advice actually turned out. Best-effort and
	// deliberately non-fatal: this is one more piece of evidence, and settling
	// history walks a net value series per code upstream. A failure leaves the
	// prompt forbidding any mention of a track record, which is the safe state —
	// an empty record would read as "you have never been right".
	if s.trackRecord != nil {
		recordCtx, cancelRecord := context.WithTimeout(ctx, trackRecordBudget)
		record, err := s.trackRecord.TrackRecord(recordCtx, userID)
		cancelRecord()
		if err != nil {
			log.Printf("recommendation: track record for %s: %v", userID, err)
		} else if record != nil {
			input.TrackRecord = record
		}
	}
	draft, err := s.ai.RecommendTargets(ctx, input, aiConfig)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	targets, warnings, err := s.validateTargets(ctx, draft.Targets, portfolio, domain.CoveredIndustries(positions), aiConfig)
	if err != nil {
		return domain.RecommendationRun{}, err
	}
	warnings = append(append(contextWarnings, exploreWarnings...), warnings...)
	actions, computeWarnings := domain.ComputeRecommendationActions(domain.ComputeRecommendationActionsArgs{
		Positions:      positions,
		Targets:        targets,
		CashAmount:     portfolio.CashAmount,
		Rules:          rules,
		TodayChangePct: todayChange,
	})
	warnings = append(warnings, draft.Warnings...)
	warnings = append(warnings, computeWarnings...)
	return domain.RecommendationRun{
		PortfolioID:      portfolio.ID,
		TriggeredBy:      trigger,
		Status:           domain.RecommendationRunCompleted,
		RiskProfile:      portfolio.RiskProfile.Normalized(),
		CashAmount:       portfolio.CashAmount,
		TotalAssetAmount: total,
		Targets:          targets,
		Actions:          actions,
		Report:           draft.Report,
		Warnings:         warnings,
	}, nil
}

// trackRecordBudget bounds the settlement of past advice. It walks one net value
// history per distinct code, and the rebalance the user asked for must not wait
// on a hint behind a slow upstream. Running out costs the calibration, not the
// run.
const trackRecordBudget = 45 * time.Second

// validateTargets returns the validated targets and any warnings, or an error
// if validation itself could not be carried out (see the err branch below).
func (s *RecommendationService) validateTargets(ctx context.Context, targets []domain.RecommendationTarget, portfolio domain.Portfolio, covered map[string]bool, aiConfig domain.AIConfig) ([]domain.RecommendationTarget, []string, error) {
	existing := map[string]struct{}{}
	for _, holding := range portfolio.Holdings {
		existing[domain.NormalizeCode(holding.Code)] = struct{}{}
	}
	out := make([]domain.RecommendationTarget, 0, len(targets))
	warnings := []string{}
	// recommendation_target is keyed on (run_id, code) and
	// recommendation_action on (run_id, type, code), so a repeated code fails
	// the insert and rolls back the whole run. It also doubles the delta applied
	// to that position, breaking the per-asset weight cap. The industry path
	// already dedupes for the same reason.
	seen := map[string]struct{}{}
	// Counted rather than warned per target: one line at the end says a prompt
	// regression happened, where a line per row would drown the risk-rule warnings
	// this same list carries.
	missingConfidence := 0
	// Blank codes are counted for the same reason and for one more: "" is a code
	// as far as (run_id, code) is concerned, so two of them fail the insert and
	// roll back a run that otherwise had real advice in it.
	emptyCodes := 0
	for _, target := range targets {
		target.Code = domain.NormalizeCode(target.Code)
		// Clamped rather than rejected. A model that answers 150 has still ranked
		// this target above the others, and dropping the position over a formatting
		// slip would cost a holding for nothing.
		if target.Confidence != nil {
			clamped := min(100, max(0, *target.Confidence))
			target.Confidence = &clamped
		} else if target.Code != "" {
			missingConfidence++
		}
		if target.Code == "" {
			// The first blank row is kept: it is how a prompt regression shows up
			// on the page instead of silently shortening the list. Every one after
			// it is dropped, because a second row keyed on (run_id, "") fails the
			// insert and takes the whole run down with it.
			emptyCodes++
			if emptyCodes > 1 {
				continue
			}
			target.Validated = false
			target.Warning = "代码为空"
			out = append(out, target)
			continue
		}
		if _, dup := seen[target.Code]; dup {
			warnings = append(warnings, fmt.Sprintf("AI 重复推荐了 %s，已忽略重复项", target.Code))
			continue
		}
		seen[target.Code] = struct{}{}
		_, exists := existing[target.Code]
		target.IsNew = !exists
		if s.validator == nil {
			target.Validated = true
			out = append(out, target)
			continue
		}
		quote, ok, err := s.validator.ValidateFundOrETF(ctx, target.Code, aiConfig.TushareToken)
		if err != nil {
			// "Couldn't check" is not "isn't a fund". An unvalidated target is
			// dropped from the target set, which makes every current holding
			// weight-zero — i.e. a sell-everything plan. A few upstream timeouts
			// must not produce that, so abandon the run instead.
			return nil, nil, fmt.Errorf("校验标的 %s 失败：%w", target.Code, err)
		}
		if !ok {
			target.Validated = false
			target.Warning = "不是场外基金或 ETF"
			warnings = append(warnings, fmt.Sprintf("%s 未通过基金/ETF 校验", target.Code))
			out = append(out, target)
			continue
		}
		target.Validated = true
		// The validator's name wins over the AI's: the sector judgment below is
		// nothing but a match against this string, and the model is free to
		// abbreviate, mistype or omit it.
		if quote.Name != "" {
			target.Name = quote.Name
		}
		// Captured here because this is the only moment it exists: the quote goes
		// out of scope with the run, and a target written without it can never be
		// settled. Absent stays absent — a zero would be used as a divisor once the
		// settlement lands and would report an unevaluable fund as a +∞% triumph.
		//
		// Cumulative net value only. Unit net value drops by the dividend on a
		// distribution date, so a return computed from it reads a payout as a loss.
		if nav, err := strconv.ParseFloat(strings.TrimSpace(quote.AccumulatedNetValue), 64); err == nil && nav > 0 {
			target.EntryNav = &nav
			target.EntryNavDate = quote.Date
		}
		if target.IsNew {
			target.IsNewSector = isNewSectorTarget(target.Name, covered)
			if warn := chaseHighWarning(quote); warn != "" {
				warnings = append(warnings, warn)
			}
		}
		out = append(out, target)
	}
	if missingConfidence > 0 {
		warnings = append(warnings, fmt.Sprintf("AI 有 %d 只标的没给置信度", missingConfidence))
	}
	switch {
	case emptyCodes == 1:
		warnings = append(warnings, "AI 推荐了空代码标的")
	case emptyCodes > 1:
		warnings = append(warnings, fmt.Sprintf("AI 推荐了 %d 个空代码标的，只保留了第一个", emptyCodes))
	}
	return out, warnings, nil
}

// isNewSectorTarget reports whether a name belongs only to sectors the
// portfolio has no exposure to. A name that matches no sector at all (a broad
// index, a bond fund) is not new-sector: it opens no new exposure to budget for.
func isNewSectorTarget(name string, covered map[string]bool) bool {
	industries := domain.IndustriesForName(name)
	if len(industries) == 0 {
		return false
	}
	for _, industry := range industries {
		if covered[industry.Key] {
			return false
		}
	}
	return true
}

// chaseWarnReturn1M is the trailing 1-month gain, in percent, above which a
// newly recommended fund earns an explicit 追高 warning. The prompt already
// tells the AI not to chase run-ups without a thesis, but the AI proposes new
// codes it has no input data for — this check re-reads the validator's real
// quote so the judgment doesn't rest on the model's word alone.
const chaseWarnReturn1M = 15.0

func chaseHighWarning(quote domain.AssetQuote) string {
	if quote.Performance == nil || quote.Performance.Return1M < chaseWarnReturn1M {
		return ""
	}
	name := quote.Name
	if name == "" {
		name = quote.Code
	}
	return fmt.Sprintf("新增标的 %s 近1月已上涨 %.1f%%，属于追高买入，请确认存在持续上行依据", name, quote.Performance.Return1M)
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
	// Sells first: a rebalance funds its buys from its sells, and the actions
	// arrive in whatever order reads best in the report. Applying them in array
	// order would reject a swap that is perfectly fundable.
	ordered := make([]domain.RecommendationAction, 0, len(actions))
	for _, action := range actions {
		if action.Type == domain.RecommendationActionSell {
			ordered = append(ordered, action)
		}
	}
	for _, action := range actions {
		if action.Type != domain.RecommendationActionSell {
			ordered = append(ordered, action)
		}
	}
	// Running balances stay unrounded. Rounding cash to whole cents after every
	// step lost up to half a cent each time, so a swap that funds itself exactly
	// — sell 33.333 of A, buy 33.333 of B — saw only 33.33 in cash and came back
	// as a 409. Across a 20-position rebalance the shortfall compounded. Whole
	// cents are a property of what gets stored, so the rounding happens once, at
	// the end; the epsilon then only has to absorb float64 representation error.
	const epsilon = 1e-6
	// The codes an executable action actually moved. Only their 成本/持有收益 get
	// rewritten below: BuildBookPnL reads the stored 持有收益 rather than
	// re-subtracting, precisely so a hand-edited row may disagree with 金额 − 成本,
	// and a 调仓 that never touched that row has no business overruling it.
	touched := map[string]bool{}
	for _, action := range ordered {
		if !action.Executable {
			continue
		}
		code := domain.NormalizeCode(action.Code)
		if action.Amount < 0 {
			return domain.Portfolio{}, fmt.Errorf("%w：操作金额不能为负", domain.ErrInvalidRecommendation)
		}
		holding := amounts[code]
		switch action.Type {
		case domain.RecommendationActionSell:
			if holding.Amount+epsilon < action.Amount {
				return domain.Portfolio{}, ErrRecommendationConflict
			}
			// Cost follows the money out, by the share that left. This is the moving
			// weighted average BuildLedgerBasis amortizes with: what is sold and what
			// stays are the same asset at the same price, so splitting by 金额 splits
			// by shares. Leaving the whole cost on a shrunken position would report a
			// loss the reader never took.
			if holding.Amount > 0 && holding.CostAmount > 0 {
				holding.CostAmount *= (holding.Amount - action.Amount) / holding.Amount
			}
			holding.Amount -= action.Amount
			cash += action.Amount
			touched[code] = true
			amounts[code] = holding
		case domain.RecommendationActionBuy:
			if cash+epsilon < action.Amount {
				return domain.Portfolio{}, ErrRecommendationConflict
			}
			if holding.Code == "" {
				holding = domain.Holding{Code: code, Name: action.Name}
				order = append(order, code)
			}
			// The new money buys at today's price, so it costs exactly what it spent.
			// Added onto a position whose cost is unrecorded it buys nothing knowable:
			// a 0 cost is an empty form field, not shares acquired for free, and
			// calling the top-up the whole row's cost would book the old position's
			// entire value as profit.
			if holding.Amount <= 0 || holding.CostAmount > 0 {
				holding.CostAmount += action.Amount
			}
			holding.Amount += action.Amount
			cash -= action.Amount
			touched[code] = true
			amounts[code] = holding
		}
	}
	holdings := make([]domain.Holding, 0, len(order))
	for _, code := range order {
		holding := amounts[code]
		holding.Amount = domainAmountRound(holding.Amount)
		if touched[code] {
			holding.CostAmount = domainAmountRound(holding.CostAmount)
			// 持有收益 is 金额 − 成本 everywhere else in the app, and this row's 金额 just
			// moved. Only where a cost exists — a gain against a zero cost would report
			// the whole position as profit — and zeroed otherwise, because the figure
			// standing there describes a position size the book no longer holds.
			holding.HoldingGain = 0
			if holding.CostAmount > 0 {
				holding.HoldingGain = domainAmountRound(holding.Amount - holding.CostAmount)
			}
		}
		if holding.Amount > 0.009 {
			holdings = append(holdings, holding)
		}
	}
	portfolio.CashAmount = domainAmountRound(cash)
	portfolio.Holdings = holdings
	return portfolio, nil
}

func domainAmountRound(value float64) float64 {
	return math.Round(value*100) / 100
}
