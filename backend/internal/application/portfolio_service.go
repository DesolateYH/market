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

type PortfolioServiceArgs struct {
	MarketDataProvider MarketDataProvider
	AIAnalyzer         AIAnalyzer
}

type PortfolioService struct {
	marketDataProvider MarketDataProvider
	aiAnalyzer         AIAnalyzer
}

func NewPortfolioService(args PortfolioServiceArgs) PortfolioService {
	return PortfolioService{
		marketDataProvider: args.MarketDataProvider,
		aiAnalyzer:         args.AIAnalyzer,
	}
}

type AnalyzePortfolioCommand struct {
	Holdings []domain.Holding `json:"holdings"`
	AIConfig domain.AIConfig  `json:"ai_config"`
}

func (s PortfolioService) GetQuote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error) {
	normalizedCode := domain.NormalizeCode(code)
	if normalizedCode == "" {
		return domain.AssetQuote{}, fmt.Errorf("%w: code is required", domain.ErrInvalidHolding)
	}
	return s.marketDataProvider.Quote(ctx, normalizedCode, tushareToken)
}

func (s PortfolioService) AnalyzePortfolio(ctx context.Context, command AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	if len(command.Holdings) == 0 {
		return domain.PortfolioAnalysis{}, fmt.Errorf("%w: holdings are required", domain.ErrInvalidHolding)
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
		Holdings:    make([]domain.AnalyzedHolding, 0, len(command.Holdings)),
		Warnings:    []string{},
		DataSources: []string{},
		GeneratedAt: time.Now().UTC(),
	}
	dataSources := map[string]struct{}{}

	for _, holding := range command.Holdings {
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

	for source := range dataSources {
		analysis.DataSources = append(analysis.DataSources, source)
	}

	report, err := s.aiAnalyzer.AnalyzePortfolio(ctx, analysis, command.AIConfig)
	if err != nil {
		return domain.PortfolioAnalysis{}, err
	}
	analysis.Report = report

	return analysis, nil
}
