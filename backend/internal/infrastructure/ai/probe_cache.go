package ai

import (
	"context"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// ACPProber 是探测 ACP agent 配置项的能力（ACPAnalyzer 实现）。
type ACPProber interface {
	ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error)
}

type probeCacheEntry struct {
	options []domain.ACPProbedOption
	expires int64
}

// CachingProber 在 inner 外包一层带 TTL 的内存缓存，按 agent+命令签名缓存，
// 避免重复起 npx 子进程。
type CachingProber struct {
	inner ACPProber
	ttl   int64
	now   func() int64
	mu    sync.Mutex
	cache map[string]probeCacheEntry
}

func NewCachingProber(inner ACPProber, ttlSeconds int64) *CachingProber {
	return &CachingProber{
		inner: inner,
		ttl:   ttlSeconds,
		now:   func() int64 { return time.Now().Unix() },
		cache: make(map[string]probeCacheEntry),
	}
}

func (p *CachingProber) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	key := probeCacheKey(config)
	p.mu.Lock()
	if e, ok := p.cache[key]; ok && e.expires > p.now() {
		opts := e.options
		p.mu.Unlock()
		return opts, nil
	}
	p.mu.Unlock()

	opts, err := p.inner.ProbeOptions(ctx, config)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.cache[key] = probeCacheEntry{options: opts, expires: p.now() + p.ttl}
	p.mu.Unlock()
	return opts, nil
}

func probeCacheKey(config domain.AIConfig) string {
	c := config.ACPConfig
	parts := append([]string{string(c.Agent), c.Command, c.Cwd}, c.Args...)
	return strings.Join(parts, "\x00")
}

// compile-time interface assertions
var _ ACPProber = ACPAnalyzer{}
var _ ACPProber = (*CachingProber)(nil)
