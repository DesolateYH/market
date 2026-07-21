package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"market-backend/internal/domain"
)

const (
	digestMaxArticles  = 60             // 每次最多喂给模型的文章数
	digestFallbackSpan = 24 * time.Hour // 首次或间隔过大时回看的窗口
	digestRetainCount  = 30             // 保留的历史 digest 条数
)

// DigestNewsSource 提供最近新闻（由 NewsRepository.RecentNews 实现）。
type DigestNewsSource interface {
	RecentNews(ctx context.Context, limit int) ([]domain.NewsItem, error)
}

// DigestRepo 持久化解读（由 repository.NewsDigestRepository 实现）。
type DigestRepo interface {
	Insert(ctx context.Context, d domain.NewsDigest) error
	Latest(ctx context.Context) (domain.NewsDigest, bool, error)
	LatestCompleted(ctx context.Context) (domain.NewsDigest, bool, error)
	ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error)
	Prune(ctx context.Context, keep int) (int64, error)
}

// DigestAI 把新闻总结为结构化解读（由 ai.NewsDigestStructurer 实现）。
type DigestAI interface {
	Summarize(ctx context.Context, items []domain.NewsItem, config domain.AIConfig) (domain.NewsDigestDraft, error)
}

// DigestAIConfigSource 提供全局 digest AI 配置（由 SettingsService 实现）。
type DigestAIConfigSource interface {
	GetDigestAIConfig(ctx context.Context) (domain.AIConfig, error)
}

type NewsDigestServiceArgs struct {
	News    DigestNewsSource
	Digests DigestRepo
	AI      DigestAI
	Config  DigestAIConfigSource
	Now     func() time.Time
	IDFunc  func() string
}

type NewsDigestService struct {
	news   DigestNewsSource
	repo   DigestRepo
	ai     DigestAI
	config DigestAIConfigSource
	now    func() time.Time
	idFunc func() string
}

func NewNewsDigestService(args NewsDigestServiceArgs) *NewsDigestService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	idFunc := args.IDFunc
	if idFunc == nil {
		idFunc = uuid.NewString
	}
	return &NewsDigestService{
		news: args.News, repo: args.Digests, ai: args.AI,
		config: args.Config, now: now, idFunc: idFunc,
	}
}

// Generate 生成一份解读并落库。返回 digest ID；若因未配置或无新文章而跳过，返回空 ID 和 nil error。
func (s *NewsDigestService) Generate(ctx context.Context) (string, error) {
	cfg, err := s.config.GetDigestAIConfig(ctx)
	if err != nil {
		return "", err
	}
	if err := cfg.Validate(); err != nil {
		// 未配置全局 AI：静默跳过，不污染定时任务日志为错误。
		return "", nil
	}

	windowFrom := s.now().Add(-digestFallbackSpan).Unix()
	if last, ok, err := s.repo.LatestCompleted(ctx); err == nil && ok && last.WindowTo > windowFrom {
		windowFrom = last.WindowTo
	}
	windowTo := s.now().Unix()

	recent, err := s.news.RecentNews(ctx, digestMaxArticles)
	if err != nil {
		return "", err
	}
	items := make([]domain.NewsItem, 0, len(recent))
	for _, it := range recent {
		if it.PublishedAt > windowFrom {
			items = append(items, it)
		}
	}
	if len(items) == 0 {
		return "", nil // 无新文章，跳过
	}

	id := s.idFunc()
	draft, aiErr := s.ai.Summarize(ctx, items, cfg)
	if aiErr != nil {
		// 落一条 failed 记录便于前端/排查感知，再把错误抛回给调用方。
		failed := domain.NewsDigest{
			ID: id, WindowFrom: windowFrom, WindowTo: windowTo, ArticleCount: len(items),
			Model: cfg.ModelLabel(), Status: domain.DigestStatusFailed,
			Warnings: []string{}, Industries: []domain.IndustryImpact{},
			ErrorMessage: aiErr.Error(), CreatedAt: s.now(),
		}
		if insErr := s.repo.Insert(ctx, failed); insErr != nil {
			return "", fmt.Errorf("ai failed (%v); persist failed (%w)", aiErr, insErr)
		}
		return id, aiErr
	}

	digest := domain.NewsDigest{
		ID: id, WindowFrom: windowFrom, WindowTo: windowTo, ArticleCount: len(items),
		Summary: draft.Summary, Industries: draft.Industries, Model: cfg.ModelLabel(),
		Status: domain.DigestStatusCompleted, Warnings: orEmptyStrings(draft.Warnings),
		CreatedAt: s.now(),
	}
	if digest.Industries == nil {
		digest.Industries = []domain.IndustryImpact{}
	}
	if err := s.repo.Insert(ctx, digest); err != nil {
		return "", err
	}
	if _, err := s.repo.Prune(ctx, digestRetainCount); err != nil {
		// Prune best-effort，不阻塞主流程。
		_ = err
	}
	return id, nil
}

func (s *NewsDigestService) Latest(ctx context.Context) (domain.NewsDigest, bool, error) {
	return s.repo.LatestCompleted(ctx)
}

func (s *NewsDigestService) ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error) {
	return s.repo.ListRecent(ctx, limit)
}

func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
