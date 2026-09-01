package application

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"market-backend/internal/domain"
)

// AnalysisRunRepo is the persistence port for analysis runs.
type AnalysisRunRepo interface {
	Create(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy) (string, error)
	CreateQuick(ctx context.Context, userID string, trigger domain.TriggeredBy) (string, error)
	Complete(ctx context.Context, id string, result domain.AnalysisRun) error
	Fail(ctx context.Context, id string, message string) error
}

// MarketCache stores quote snapshots for later performance reconstruction.
type MarketCache interface {
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

// PortfolioAnalyzer is the analysis engine. The concrete PortfolioService satisfies this.
type PortfolioAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, command AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error)
}

// ConfigSource provides the stored AI + source configuration (SettingsService satisfies this).
type ConfigSource interface {
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
	GetSourceConfig(ctx context.Context) (domain.SourceConfig, error)
}

// VerdictRecorder compresses a finished analysis into machine-readable
// judgements so it can be scored later. Optional (may be nil).
//
// It returns warnings, never an error: the report is the primary product and is
// already written by the time this runs.
type VerdictRecorder interface {
	RecordForRun(ctx context.Context, userID, runID string, analysis domain.PortfolioAnalysis, config domain.AIConfig) []string
}

// AlertEvaluator evaluates a portfolio's alert rules after a run. Optional (may be nil).
type AlertEvaluator interface {
	EvaluatePortfolio(ctx context.Context, userID, portfolioID string) (EvaluationSummary, error)
}

// OrchestratorTrades reads one book's ledger (repository.TradeRepository).
// Optional: a deployment without it analyses exactly as before, and the prompt
// says the ledger is missing rather than letting the model invent one.
type OrchestratorTrades interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error)
}

type AnalysisOrchestratorArgs struct {
	Portfolios     PortfolioRepo
	Runs           AnalysisRunRepo
	MarketCache    MarketCache
	Analyzer       PortfolioAnalyzer
	Config         ConfigSource
	AlertEvaluator AlertEvaluator
	Verdicts       VerdictRecorder
	Trades         OrchestratorTrades
	// Flows and IndexCloses are the two halves of the market context handed to
	// the report. Both optional and independent — see loadMarketContext.
	Flows       MarketContextProvider // optional
	IndexCloses IndexCloseSource      // optional
}

type AnalysisOrchestrator struct {
	portfolios     PortfolioRepo
	runs           AnalysisRunRepo
	marketCache    MarketCache
	analyzer       PortfolioAnalyzer
	config         ConfigSource
	alertEvaluator AlertEvaluator
	verdicts       VerdictRecorder
	trades         OrchestratorTrades
	flows          MarketContextProvider
	indexCloses    IndexCloseSource
}

func NewAnalysisOrchestrator(args AnalysisOrchestratorArgs) *AnalysisOrchestrator {
	return &AnalysisOrchestrator{
		portfolios:     args.Portfolios,
		runs:           args.Runs,
		marketCache:    args.MarketCache,
		analyzer:       args.Analyzer,
		config:         args.Config,
		alertEvaluator: args.AlertEvaluator,
		verdicts:       args.Verdicts,
		trades:         args.Trades,
		flows:          args.Flows,
		indexCloses:    args.IndexCloses,
	}
}

// RunAndPersist loads a portfolio, runs an analysis using stored config, persists the
// run record, and caches the observed quotes. Returns the run id. On analysis failure
// the run is marked failed and the error is returned. An optional progress callback
// receives stage events while the analysis runs.
func (o *AnalysisOrchestrator) RunAndPersist(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy, onProgress ...func(domain.AnalysisProgress)) (string, error) {
	return o.RunModeAndPersist(ctx, userID, portfolioID, trigger, domain.AnalysisModeStandard, onProgress...)
}

// RunModeAndPersist is RunAndPersist with the analysis mode chosen explicitly.
// Debate mode costs three model calls, so it is never the default a scheduled
// job or an untouched button falls into.
func (o *AnalysisOrchestrator) RunModeAndPersist(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy, mode domain.AnalysisMode, onProgress ...func(domain.AnalysisProgress)) (string, error) {
	portfolio, err := o.portfolios.Get(ctx, userID, portfolioID)
	if err != nil {
		return "", err
	}
	if len(portfolio.Holdings) == 0 {
		return "", fmt.Errorf("%w：组合里没有持仓", domain.ErrInvalidPortfolio)
	}

	aiConfig, err := o.config.GetAIConfig(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("orchestrator: load ai config: %w", err)
	}
	sourceConfig, err := o.config.GetSourceConfig(ctx)
	if err != nil {
		return "", fmt.Errorf("orchestrator: load source config: %w", err)
	}

	runID, err := o.runs.Create(ctx, userID, portfolioID, trigger)
	if err != nil {
		return "", fmt.Errorf("orchestrator: create run: %w", err)
	}

	var progress func(domain.AnalysisProgress)
	if len(onProgress) > 0 {
		progress = onProgress[0]
	}
	// Best-effort like every other evidence source: a ledger that cannot be read
	// leaves the prompt saying so, which is what stops the model narrating a
	// trading history it never saw.
	var ledger *domain.LedgerBasis
	if o.trades != nil {
		if trades, err := o.trades.ListByPortfolio(ctx, userID, portfolioID); err != nil {
			log.Printf("orchestrator: ledger for %s: %v", portfolioID, err)
		} else if len(trades) > 0 {
			basis := domain.BuildLedgerBasis(chronological(trades))
			ledger = &basis
		}
	}

	// The room the book is sitting in. Best-effort like the ledger: a report that
	// calls a position risky, or a drawdown an opportunity, is making a claim
	// about the market, and without this it was making it from the holdings alone.
	marketContext, contextWarnings := loadMarketContext(ctx, o.flows, o.indexCloses)

	analysis, err := o.analyzer.AnalyzePortfolio(ctx, AnalyzePortfolioCommand{
		Holdings:      portfolio.Holdings,
		AIConfig:      aiConfig,
		SourceConfig:  sourceConfig,
		Mode:          mode,
		OnProgress:    progress,
		Ledger:        ledger,
		MarketContext: marketContext,
	})
	if err != nil {
		cleanupCtx, cancelCleanup := cleanupContext(ctx)
		failErr := o.runs.Fail(cleanupCtx, runID, err.Error())
		cancelCleanup()
		if failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}

	// A missing market signal has to reach the reader with the report, or the
	// absence looks like the model chose not to mention the market.
	analysis.Warnings = append(analysis.Warnings, contextWarnings...)

	observedAt := time.Now().Unix()
	for _, h := range analysis.Holdings {
		if h.Quote.Code == "" {
			continue
		}
		if err := o.marketCache.Put(ctx, h.Quote, observedAt); err != nil {
			// Caching is best-effort; do not fail the run on a cache error.
			continue
		}
	}

	// Verdicts run before Complete so their warnings travel with the run record
	// rather than in a second write nobody reads. Everything they can go wrong
	// with comes back as a warning — the report is already written.
	if o.verdicts != nil {
		if progress != nil {
			progress(domain.AnalysisProgress{Stage: domain.StageAI, Message: "提取可对账的结构化判断"})
		}
		analysis.Warnings = append(analysis.Warnings, o.verdicts.RecordForRun(ctx, userID, runID, analysis, aiConfig)...)
	}

	result := domain.AnalysisRun{
		SourceConfig:  sourceConfig,
		Holdings:      analysis.Holdings,
		Summary:       analysis.Summary,
		Report:        analysis.Report,
		Warnings:      analysis.Warnings,
		SourceResults: analysis.SourceResults,
		DataSources:   analysis.DataSources,
		Mode:          analysis.Mode,
		Debate:        analysis.Debate,
	}
	if err := o.runs.Complete(ctx, runID, result); err != nil {
		return runID, fmt.Errorf("orchestrator: complete run: %w", err)
	}

	if o.alertEvaluator != nil {
		// Alerts are best-effort; a failure here must not fail the analysis run.
		_, _ = o.alertEvaluator.EvaluatePortfolio(ctx, userID, portfolioID)
	}

	return runID, nil
}

// RunQuickAndPersist runs a one-off analysis from a fully-formed command (config
// already merged by the caller) and persists it as a portfolio-less run. Returns
// the run id. On failure the run is marked failed and the error is returned. An
// optional progress callback receives stage events while the analysis runs.
func (o *AnalysisOrchestrator) RunQuickAndPersist(ctx context.Context, userID string, command AnalyzePortfolioCommand, onProgress ...func(domain.AnalysisProgress)) (string, error) {
	if len(command.Holdings) == 0 {
		return "", fmt.Errorf("%w：请至少提供一个持仓", domain.ErrInvalidHolding)
	}
	// Quick analysis uses the same global source config as portfolio/scheduled
	// analysis, so the evidence set is consistent across all entry points.
	sourceConfig, err := o.config.GetSourceConfig(ctx)
	if err != nil {
		return "", fmt.Errorf("orchestrator: load source config: %w", err)
	}
	command.SourceConfig = sourceConfig
	runID, err := o.runs.CreateQuick(ctx, userID, domain.TriggeredByManual)
	if err != nil {
		return "", fmt.Errorf("orchestrator: create quick run: %w", err)
	}
	if len(onProgress) > 0 {
		command.OnProgress = onProgress[0]
	}
	analysis, err := o.analyzer.AnalyzePortfolio(ctx, command)
	if err != nil {
		cleanupCtx, cancelCleanup := cleanupContext(ctx)
		failErr := o.runs.Fail(cleanupCtx, runID, err.Error())
		cancelCleanup()
		if failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}

	observedAt := time.Now().Unix()
	for _, h := range analysis.Holdings {
		if h.Quote.Code == "" {
			continue
		}
		_ = o.marketCache.Put(ctx, h.Quote, observedAt)
	}

	result := domain.AnalysisRun{
		SourceConfig:  command.SourceConfig,
		Holdings:      analysis.Holdings,
		Summary:       analysis.Summary,
		Report:        analysis.Report,
		Warnings:      analysis.Warnings,
		SourceResults: analysis.SourceResults,
		DataSources:   analysis.DataSources,
		Mode:          analysis.Mode,
		Debate:        analysis.Debate,
	}
	if err := o.runs.Complete(ctx, runID, result); err != nil {
		return runID, fmt.Errorf("orchestrator: complete quick run: %w", err)
	}
	return runID, nil
}
