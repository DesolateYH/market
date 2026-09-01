package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

const (
	industryEnrichLimit    = 15
	industryShortlistLimit = 12
)

type IndustryCandidateSource interface {
	SearchTheme(ctx context.Context, keyword string) ([]domain.FundMatchCandidate, error)
}

type IndustryQuoteProvider interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

// IndustryQuoteCache is optional (nil-safe). Reuses the market data cache so
// repeated/overlapping industry queries don't refetch every fund from EastMoney.
type IndustryQuoteCache interface {
	RecentByCode(ctx context.Context, code string, limit int) ([]repository.CachedQuote, error)
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

type IndustryFundAI interface {
	CurateFunds(ctx context.Context, in domain.IndustryCurationInput, config domain.AIConfig) (domain.IndustryCurationDraft, error)
}

type IndustryAIConfigSource interface {
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
}

type IndustryRunRepo interface {
	Create(ctx context.Context, userID string, industry domain.Industry) (string, error)
	Complete(ctx context.Context, id string, run domain.IndustryFundRun) error
	Fail(ctx context.Context, id, message string) error
	Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error)
	ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error)
}

type IndustryFundServiceArgs struct {
	Candidates IndustryCandidateSource
	Quotes     IndustryQuoteProvider
	Cache      IndustryQuoteCache // optional
	AI         IndustryFundAI
	Runs       IndustryRunRepo
	Config     IndustryAIConfigSource
	Flows      MarketContextProvider // optional
	// IndexCloses backs the market-position half of market_context; see
	// loadMarketContext. Optional and independent of Flows.
	IndexCloses IndexCloseSource // optional
	Now         func() time.Time
}

type IndustryFundService struct {
	shortlist   IndustryShortlistBuilder
	ai          IndustryFundAI
	runs        IndustryRunRepo
	config      IndustryAIConfigSource
	flows       MarketContextProvider
	indexCloses IndexCloseSource
	now         func() time.Time
}

func NewIndustryFundService(args IndustryFundServiceArgs) *IndustryFundService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &IndustryFundService{
		shortlist: IndustryShortlistBuilder{
			Candidates: args.Candidates, Quotes: args.Quotes, Cache: args.Cache, Now: now,
		},
		ai: args.AI, runs: args.Runs, config: args.Config, flows: args.Flows,
		indexCloses: args.IndexCloses, now: now,
	}
}

func (s *IndustryFundService) Generate(ctx context.Context, userID, industryKey string) (string, error) {
	industry, ok := domain.FindIndustry(industryKey)
	if !ok {
		return "", fmt.Errorf("%w: %q", domain.ErrInvalidIndustry, industryKey)
	}
	aiConfig, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return "", err
	}
	if err := aiConfig.Validate(); err != nil {
		return "", err
	}
	runID, err := s.runs.Create(ctx, userID, industry)
	if err != nil {
		return "", err
	}
	run, err := s.buildRun(ctx, industry, aiConfig)
	if err != nil {
		cleanupCtx, cancelCleanup := cleanupContext(ctx)
		failErr := s.runs.Fail(cleanupCtx, runID, err.Error())
		cancelCleanup()
		if failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}
	if err := s.runs.Complete(ctx, runID, run); err != nil {
		return runID, err
	}
	return runID, nil
}

func (s *IndustryFundService) Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error) {
	return s.runs.Get(ctx, userID, id)
}

func (s *IndustryFundService) ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error) {
	return s.runs.ListRecent(ctx, userID, limit)
}

func (s *IndustryFundService) buildRun(ctx context.Context, industry domain.Industry, aiConfig domain.AIConfig) (domain.IndustryFundRun, error) {
	scored := s.shortlist.Shortlist(ctx, industry, aiConfig.TushareToken, industryEnrichLimit, industryShortlistLimit)
	if len(scored) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("该行业暂未找到候选基金或行情获取失败，请稍后重试")
	}
	marketContext, contextWarnings := loadMarketContext(ctx, s.flows, s.indexCloses)
	draft, err := s.ai.CurateFunds(ctx, domain.IndustryCurationInput{
		Industry: industry, Candidates: scored, MarketContext: marketContext,
	}, aiConfig)
	if err != nil {
		return domain.IndustryFundRun{}, err
	}
	picks, warnings := domain.BuildIndustryPicks(scored, draft)
	if len(picks) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("AI 未返回有效的基金推荐")
	}
	allWarnings := append([]string{}, contextWarnings...)
	allWarnings = append(allWarnings, draft.Warnings...)
	allWarnings = append(allWarnings, warnings...)
	return domain.IndustryFundRun{
		IndustryKey: industry.Key, IndustryLabel: industry.Label,
		Status: domain.IndustryRunCompleted, Picks: picks, Report: draft.Report, Warnings: allWarnings,
	}, nil
}
