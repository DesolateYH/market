package application

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
)

const (
	industryMaxCandidates     = 25
	industryEnrichConcurrency = 5
	industryCacheFreshnessSec = 6 * 60 * 60
)

// IndustryShortlistBuilder turns an industry into a scored shortlist of real
// funds: theme search for candidates, quotes to enrich them, a transparent
// composite score to rank them. Both the 基金发现 page and the 调仓建议
// exploration path need exactly this with different limits — one copy, two
// callers, no second scoring formula to drift out of sync.
type IndustryShortlistBuilder struct {
	Candidates IndustryCandidateSource
	Quotes     IndustryQuoteProvider
	Cache      IndustryQuoteCache // optional
	Now        func() time.Time   // optional, defaults to time.Now().UTC
}

// Shortlist returns up to keepLimit candidates, best score first. It returns
// nil rather than an error: a caller that cannot find candidates for one
// industry carries on with the others.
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

func (b IndustryShortlistBuilder) collectCandidates(ctx context.Context, industry domain.Industry) []string {
	seen := map[string]bool{}
	order := []string{}
	for _, kw := range industry.Keywords {
		matches, err := b.Candidates.SearchTheme(ctx, kw)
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

func (b IndustryShortlistBuilder) enrich(ctx context.Context, codes []string, tushareToken string) []domain.IndustryCurationCandidate {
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
			quote, err := b.quoteWithCache(ctx, code, tushareToken)
			if err != nil {
				return
			}
			c := b.candidateFromQuote(quote)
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

func (b IndustryShortlistBuilder) quoteWithCache(ctx context.Context, code, tushareToken string) (domain.AssetQuote, error) {
	if b.Cache != nil {
		if rows, err := b.Cache.RecentByCode(ctx, code, 1); err == nil && len(rows) > 0 {
			if b.now().Unix()-rows[0].ObservedAt <= industryCacheFreshnessSec {
				return rows[0].Quote, nil
			}
		}
	}
	quote, err := b.Quotes.Quote(ctx, code, tushareToken)
	if err != nil {
		return domain.AssetQuote{}, err
	}
	if b.Cache != nil {
		_ = b.Cache.Put(ctx, quote, b.now().Unix())
	}
	return quote, nil
}

func (b IndustryShortlistBuilder) candidateFromQuote(q domain.AssetQuote) domain.IndustryCurationCandidate {
	c := domain.IndustryCurationCandidate{Code: domain.NormalizeCode(q.Code), Name: q.Name, FundType: q.Type}
	// The price the recommendation is made at. Recorded here because this is the
	// only moment it exists: the quote is thrown away, and a run read back
	// tomorrow cannot reconstruct what the fund was worth today.
	if nav, date, ok := entryNavFromQuote(q); ok {
		c.EntryNav = &nav
		c.EntryNavDate = date
	}
	if pct, ok := q.TodayChangePct(b.now()); ok {
		c.TodayChangePct = &pct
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
