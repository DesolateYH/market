package application

import (
	"context"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

type MarketDataProvider interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

type AIAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error)
}

type SourceCollector interface {
	Collect(ctx context.Context, config domain.SourceConfig, aiConfig domain.AIConfig, holdings []domain.Holding) []domain.SourceResult
}

// DebateAnalyzer runs the analysis as an argument: a bull case, a bear rebuttal
// that has read it, and a judge that must engage with both (ai.DebateAnalyzer).
// Optional — without it a debate-mode request falls back to a standard report.
type DebateAnalyzer interface {
	Debate(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig,
		onRound func(domain.DebateRound)) (domain.DebateTranscript, string, error)
}

// HoldingsLookThrough resolves holdings down to the stocks underneath them.
// Optional: without it the analysis is exactly what it was before, minus the
// underlying exposure section.
type HoldingsLookThrough interface {
	LookThroughHoldings(ctx context.Context, holdings []domain.Holding) domain.LookThroughResult
}

// HoldingsIndustryMix files a resolved look-through into industries. Optional,
// and deliberately takes the look-through rather than the holdings: resolving a
// second one would double every upstream disclosure fetch on the slowest path
// in the app.
type HoldingsIndustryMix interface {
	MixFrom(ctx context.Context, look domain.LookThroughResult) domain.IndustryMix
}

type PortfolioServiceArgs struct {
	MarketDataProvider MarketDataProvider
	SourceCollector    SourceCollector
	AIAnalyzer         AIAnalyzer
	LookThrough        HoldingsLookThrough
	IndustryMix        HoldingsIndustryMix
	Debate             DebateAnalyzer
}

type PortfolioService struct {
	marketDataProvider MarketDataProvider
	sourceCollector    SourceCollector
	aiAnalyzer         AIAnalyzer
	lookThrough        HoldingsLookThrough
	industryMix        HoldingsIndustryMix
	debate             DebateAnalyzer
}

func NewPortfolioService(args PortfolioServiceArgs) PortfolioService {
	return PortfolioService{
		marketDataProvider: args.MarketDataProvider,
		sourceCollector:    args.SourceCollector,
		aiAnalyzer:         args.AIAnalyzer,
		lookThrough:        args.LookThrough,
		industryMix:        args.IndustryMix,
		debate:             args.Debate,
	}
}

type AnalyzePortfolioCommand struct {
	Holdings     []domain.Holding    `json:"holdings"`
	AIConfig     domain.AIConfig     `json:"ai_config"`
	SourceConfig domain.SourceConfig `json:"source_config"`
	// Mode selects a standard single call or a three-round debate. An empty
	// value is standard.
	Mode domain.AnalysisMode `json:"mode,omitempty"`
	// Ledger is the book's own trade history, derived by the caller — the command
	// carries holdings rather than a portfolio id, so the service cannot fetch it.
	// Nil for a quick analysis, which has no book and therefore no ledger.
	Ledger *domain.LedgerBasis `json:"ledger,omitempty"`
	// MarketContext is where the market stands, derived by the caller for the same
	// reason as Ledger. Nil leaves the prompt saying the signal is missing.
	MarketContext *domain.MarketContext `json:"market_context,omitempty"`
	// OnProgress, when non-nil, is invoked synchronously as the analysis
	// enters each stage. It must not block for long.
	OnProgress func(domain.AnalysisProgress) `json:"-"`
}

func (c AnalyzePortfolioCommand) notify(p domain.AnalysisProgress) {
	if c.OnProgress != nil {
		c.OnProgress(p)
	}
}

func (s PortfolioService) GetQuote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error) {
	normalizedCode := domain.NormalizeCode(code)
	if normalizedCode == "" {
		return domain.AssetQuote{}, fmt.Errorf("%w：请填写代码", domain.ErrInvalidHolding)
	}
	return s.marketDataProvider.Quote(ctx, normalizedCode, tushareToken)
}

func (s PortfolioService) AnalyzePortfolio(ctx context.Context, command AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	if len(command.Holdings) == 0 {
		return domain.PortfolioAnalysis{}, fmt.Errorf("%w：请至少提供一个持仓", domain.ErrInvalidHolding)
	}
	if err := command.AIConfig.Validate(); err != nil {
		return domain.PortfolioAnalysis{}, err
	}

	totalAmount := 0.0
	for _, holding := range command.Holdings {
		if _, err := domain.NewHolding(holding.Code, holding.Amount); err != nil {
			return domain.PortfolioAnalysis{}, err
		}
		totalAmount += holding.Amount
	}

	analysis := domain.PortfolioAnalysis{
		Summary: domain.PortfolioSummary{
			TotalAmount:   totalAmount,
			HoldingsCount: len(command.Holdings),
		},
		Holdings:      make([]domain.AnalyzedHolding, 0, len(command.Holdings)),
		Ledger:        command.Ledger,
		MarketContext: command.MarketContext,
		Warnings:      []string{},
		DataSources:   []string{},
		GeneratedAt:   time.Now().UTC(),
	}
	dataSources := map[string]struct{}{}

	sourceConfig := command.SourceConfig
	if !sourceConfig.MarketQuotesEnabled && len(sourceConfig.InformationSources) == 0 {
		sourceConfig = domain.DefaultSourceConfig()
	}

	if sourceConfig.MarketQuotesEnabled {
		for i, holding := range command.Holdings {
			command.notify(domain.AnalysisProgress{
				Stage:   domain.StageQuotes,
				Message: fmt.Sprintf("获取行情 %s (%d/%d)", holding.Code, i+1, len(command.Holdings)),
				Current: i + 1,
				Total:   len(command.Holdings),
			})
			quote, err := s.marketDataProvider.Quote(ctx, holding.Code, command.AIConfig.TushareToken)
			if err != nil {
				warning := fmt.Sprintf("%s 行情获取失败: %v", holding.Code, err)
				analysis.Warnings = append(analysis.Warnings, warning)
				quote = domain.AssetQuote{
					Code:  holding.Code,
					Name:  holding.Code,
					Error: err.Error(),
				}
			}
			if quote.Source != "" {
				dataSources[quote.Source] = struct{}{}
			}

			analysis.Holdings = append(analysis.Holdings, domain.AnalyzedHolding{
				Code:       holding.Code,
				Amount:     holding.Amount,
				Allocation: holding.Amount / totalAmount,
				Quote:      quote,
			})
		}
	} else {
		for _, holding := range command.Holdings {
			analysis.Holdings = append(analysis.Holdings, domain.AnalyzedHolding{
				Code:       holding.Code,
				Amount:     holding.Amount,
				Allocation: holding.Amount / totalAmount,
				Quote: domain.AssetQuote{
					Code: holding.Code,
					Name: holding.Code,
				},
			})
		}
		analysis.Warnings = append(analysis.Warnings, "行情数据源已关闭")
	}

	command.notify(domain.AnalysisProgress{Stage: domain.StageSources, Message: "收集资讯源"})
	if s.sourceCollector != nil {
		analysis.SourceResults = s.sourceCollector.Collect(ctx, sourceConfig, command.AIConfig, command.Holdings)
		for _, sourceResult := range analysis.SourceResults {
			if sourceResult.Status == domain.SourceResultStatusSuccess {
				dataSources[string(sourceResult.Type)+":"+sourceResult.Name] = struct{}{}
			}
			if sourceResult.Status == domain.SourceResultStatusFailed || sourceResult.Status == domain.SourceResultStatusSkipped {
				analysis.Warnings = append(analysis.Warnings, fmt.Sprintf("%s: %s", sourceResult.Name, sourceResult.Error))
			}
		}
	}

	if s.lookThrough != nil {
		command.notify(domain.AnalysisProgress{Stage: domain.StageSources, Message: "穿透基金持仓"})
		result := s.lookThrough.LookThroughHoldings(ctx, command.Holdings)
		if result.HasEvidence() {
			analysis.LookThrough = &result
			dataSources["look_through:基金十大重仓"] = struct{}{}
			// The coverage caveat travels as a warning as well as inside the
			// result: warnings are what the UI and the report already surface, and
			// a percentage buried in a nested object gets read as a complete
			// holdings list.
			analysis.Warnings = append(analysis.Warnings, fmt.Sprintf(
				"持仓穿透基于各基金已披露的十大重仓（最早报告期 %s），合计覆盖对应基金净值的 %.1f%%，其余仓位未纳入",
				result.OldestReportDate, result.WeightedCoveragePct))
			for _, uncovered := range result.UncoveredFunds {
				analysis.Warnings = append(analysis.Warnings, fmt.Sprintf(
					"%s 未能穿透：%s", uncovered.Code, uncovered.Reason))
			}
		} else {
			analysis.Warnings = append(analysis.Warnings, "本次未取到任何基金的持仓穿透数据，报告中不含底层个股与基金重叠分析")
		}

		// Built from the look-through just resolved rather than a second one. A
		// portfolio with no disclosures still has an industry mix worth having:
		// its directly held shares classify on their own codes.
		if s.industryMix != nil {
			command.notify(domain.AnalysisProgress{Stage: domain.StageSources, Message: "归类持仓行业"})
			mix := s.industryMix.MixFrom(ctx, result)
			if len(mix.Slices) > 0 {
				analysis.IndustryMix = &mix
				dataSources["industry_mix:行业板块归类"] = struct{}{}
				// The share that could be classified is this section's coverage
				// figure, and it belongs with the warnings for the same reason the
				// look-through's does: a percentage nested inside an object gets
				// read as if it described the whole book.
				analysis.Warnings = append(analysis.Warnings, fmt.Sprintf(
					"行业分布只覆盖了 %.0f%% 的持仓金额（%.0f / %.0f 元），其余为基金未披露仓位或无行业归属的标的",
					mix.ClassifiedAmount/mix.TotalAmount*100, mix.ClassifiedAmount, mix.TotalAmount))
			}
		}
	}

	for source := range dataSources {
		analysis.DataSources = append(analysis.DataSources, source)
	}

	analysis.Mode = domain.AnalysisModeStandard
	if command.Mode.Normalized() == domain.AnalysisModeDebate && s.debate != nil {
		transcript, report, err := s.debate.Debate(ctx, analysis, command.AIConfig, func(round domain.DebateRound) {
			command.notify(domain.AnalysisProgress{Stage: domain.StageAI, Message: "AI " + round.Label()})
		})
		if err == nil {
			analysis.Mode = domain.AnalysisModeDebate
			analysis.Debate = &transcript
			analysis.Report = report
			return analysis, nil
		}
		// A failed round degrades to the standard report rather than failing the
		// run: the reader asked for an analysis, and the debate was how they
		// hoped to get it, not what they asked for. The warning names the round
		// so "深度分析" is never silently downgraded.
		analysis.Warnings = append(analysis.Warnings,
			fmt.Sprintf("%s，已退回常规分析", err.Error()))
		if transcript.HasContent() {
			// Two rounds of argument survived; keeping them costs nothing and they
			// are the part a reader could not have written themselves.
			analysis.Debate = &transcript
		}
	}

	command.notify(domain.AnalysisProgress{Stage: domain.StageAI, Message: "AI 生成分析报告"})
	report, err := s.aiAnalyzer.AnalyzePortfolio(ctx, analysis, command.AIConfig)
	if err != nil {
		return domain.PortfolioAnalysis{}, err
	}
	analysis.Report = report

	return analysis, nil
}
