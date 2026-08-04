package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

const (
	industryMaxCandidates     = 25
	industryEnrichLimit       = 15
	industryEnrichConcurrency = 5
	industryShortlistLimit    = 12
	industryCacheFreshnessSec = 6 * 60 * 60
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
	Now        func() time.Time
}

type IndustryFundService struct {
	candidates IndustryCandidateSource
	quotes     IndustryQuoteProvider
	cache      IndustryQuoteCache
	ai         IndustryFundAI
	runs       IndustryRunRepo
	config     IndustryAIConfigSource
	flows      MarketContextProvider
	now        func() time.Time
}

func NewIndustryFundService(args IndustryFundServiceArgs) *IndustryFundService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &IndustryFundService{
		candidates: args.Candidates, quotes: args.Quotes, cache: args.Cache,
		ai: args.AI, runs: args.Runs, config: args.Config, flows: args.Flows, now: now,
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
		if failErr := s.runs.Fail(ctx, runID, err.Error()); failErr != nil {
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
	codes := s.collectCandidates(ctx, industry)
	if len(codes) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("该行业暂未找到候选基金，请稍后重试")
	}
	cands := s.enrich(ctx, codes[:min(len(codes), industryEnrichLimit)], aiConfig.TushareToken)
	if len(cands) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("候选基金行情获取失败，请稍后重试")
	}
	scored := domain.ScoreCandidates(cands)
	if len(scored) > industryShortlistLimit {
		scored = scored[:industryShortlistLimit]
	}
	marketContext, contextWarnings := loadMarketContext(ctx, s.flows)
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

func (s *IndustryFundService) collectCandidates(ctx context.Context, industry domain.Industry) []string {
	seen := map[string]bool{}
	order := []string{}
	for _, kw := range industry.Keywords {
		matches, err := s.candidates.SearchTheme(ctx, kw)
		if err != nil {
			continue
		}
		for _, m := range matches {
			code := domain.NormalizeCode(m.Code)
			if code == "" || seen[code] {
				continue
			}
			seen[code] = true
			order = append(order, code)
			if len(order) >= industryMaxCandidates {
				return order
			}
		}
	}
	return order
}

func (s *IndustryFundService) enrich(ctx context.Context, codes []string, tushareToken string) []domain.IndustryCurationCandidate {
	var mu sync.Mutex
	out := []domain.IndustryCurationCandidate{}
	sem := make(chan struct{}, industryEnrichConcurrency)
	var wg sync.WaitGroup
	for _, code := range codes {
		wg.Add(1)
		sem <- struct{}{}
		go func(code string) {
			defer wg.Done()
			defer func() { <-sem }()
			quote, err := s.quoteWithCache(ctx, code, tushareToken)
			if err != nil {
				return
			}
			c := candidateFromQuote(quote)
			if c.Code == "" {
				return
			}
			mu.Lock()
			out = append(out, c)
			mu.Unlock()
		}(code)
	}
	wg.Wait()
	return out
}

func (s *IndustryFundService) quoteWithCache(ctx context.Context, code, tushareToken string) (domain.AssetQuote, error) {
	if s.cache != nil {
		if rows, err := s.cache.RecentByCode(ctx, code, 1); err == nil && len(rows) > 0 {
			if s.now().Unix()-rows[0].ObservedAt <= industryCacheFreshnessSec {
				return rows[0].Quote, nil
			}
		}
	}
	quote, err := s.quotes.Quote(ctx, code, tushareToken)
	if err != nil {
		return domain.AssetQuote{}, err
	}
	if s.cache != nil {
		_ = s.cache.Put(ctx, quote, s.now().Unix())
	}
	return quote, nil
}

func candidateFromQuote(q domain.AssetQuote) domain.IndustryCurationCandidate {
	c := domain.IndustryCurationCandidate{Code: domain.NormalizeCode(q.Code), Name: q.Name, FundType: q.Type}
	// The price the recommendation is made at. Recorded here because this is the
	// only moment it exists: the quote is thrown away, and a run read back
	// tomorrow cannot reconstruct what the fund was worth today.
	if nav, date, ok := entryNavFromQuote(q); ok {
		c.EntryNav = &nav
		c.EntryNavDate = date
	}
	if q.Performance != nil {
		c.Return1M = q.Performance.Return1M
		c.Return3M = q.Performance.Return3M
		c.Return6M = q.Performance.Return6M
		c.Return1Y = q.Performance.Return1Y
	}
	if q.Profile != nil {
		c.Manager = q.Profile.Manager
		c.ManagerStar = q.Profile.ManagerStar
		c.RankInCategory = q.Profile.RankInCategory
		c.CategoryTotal = q.Profile.CategoryTotal
		c.ScaleYi = q.Profile.ScaleYi
		if dd, ok := domain.DrawdownFromRecentHigh(q.Profile.NetValueTrend); ok {
			c.DrawdownFromRecentHighPct = &dd
		}
	}
	return c
}

// entryNavFromQuote reads the 累计净值 and the trading day it belongs to.
//
// 累计净值 rather than 单位净值: the latter drops by the dividend on a
// distribution date, so a return computed from it reports a loss nobody took.
// Both halves are required — a value without a date cannot be located in a net
// value series, and a date without a value has nothing to divide — and anything
// non-positive is missing data, not a price.
func entryNavFromQuote(q domain.AssetQuote) (float64, string, bool) {
	date := strings.TrimSpace(q.Date)
	if date == "" {
		return 0, "", false
	}
	nav, err := strconv.ParseFloat(strings.TrimSpace(q.AccumulatedNetValue), 64)
	if err != nil || nav <= 0 || math.IsInf(nav, 0) {
		return 0, "", false
	}
	return nav, date, true
}
