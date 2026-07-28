package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"

	"market-backend/internal/domain"
)

// ErrDigestUpstream marks a Generate failure that originated from the AI /
// upstream call (not a local config or DB error), so the HTTP layer can map it
// to 502 instead of a blanket 500.
var ErrDigestUpstream = errors.New("news digest upstream failure")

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

// DigestUserSource 列出通知对象（由 repository.UserRepository 实现）。
type DigestUserSource interface {
	ListAll(ctx context.Context) ([]domain.User, error)
}

// DigestNotifier 派发站内通知（由 NotificationService 实现）。
type DigestNotifier interface {
	Dispatch(ctx context.Context, userID string, n domain.Notification, channels []string) (string, error)
}

type NewsDigestServiceArgs struct {
	News     DigestNewsSource
	Digests  DigestRepo
	AI       DigestAI
	Config   DigestAIConfigSource
	Users    DigestUserSource
	Notifier DigestNotifier
	Now      func() time.Time
	IDFunc   func() string
}

type NewsDigestService struct {
	news     DigestNewsSource
	repo     DigestRepo
	ai       DigestAI
	config   DigestAIConfigSource
	users    DigestUserSource
	notifier DigestNotifier
	now      func() time.Time
	idFunc   func() string
	genMu    sync.Mutex // serializes Generate; a concurrent call is skipped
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
		config: args.Config, users: args.Users, notifier: args.Notifier,
		now: now, idFunc: idFunc,
	}
}

// Generate 生成一份解读并落库。返回 digest ID；若因未配置或无新文章而跳过，返回空 ID 和 nil error。
func (s *NewsDigestService) Generate(ctx context.Context) (string, error) {
	// Only one generation may run at a time. The daily cron and the admin
	// refresh endpoint can fire concurrently; without this guard both read the
	// same window, both insert a digest and both notify every user.
	if !s.genMu.TryLock() {
		return "", nil
	}
	defer s.genMu.Unlock()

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
	// Compare against when the item was FETCHED, not when it was published.
	// News is fetched on its own 20-minute loop while digests run on a cron, so
	// an article published at 12:25 and fetched at 12:40 did not exist during
	// the 12:30 digest — and by the next one the cursor has moved past 12:25,
	// so it would never appear in any digest at all.
	items := make([]domain.NewsItem, 0, len(recent))
	for _, it := range recent {
		arrived := it.FetchedAt
		if arrived == 0 {
			arrived = it.PublishedAt // older rows predate the column
		}
		if arrived > windowFrom {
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
		return id, fmt.Errorf("%w: %v", ErrDigestUpstream, aiErr)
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
	s.notifyUsers(ctx, digest)
	return id, nil
}

// notifyUsers 给所有用户发一条站内通知；best-effort，失败只记日志不影响生成。
func (s *NewsDigestService) notifyUsers(ctx context.Context, digest domain.NewsDigest) {
	if s.users == nil || s.notifier == nil {
		return
	}
	users, err := s.users.ListAll(ctx)
	if err != nil {
		log.Printf("news digest: list users for notify: %v", err)
		return
	}
	body := digest.Summary
	if runes := []rune(body); len(runes) > 120 {
		body = string(runes[:120]) + "…"
	}
	payload, _ := json.Marshal(map[string]string{"digest_id": digest.ID})
	for _, u := range users {
		if _, err := s.notifier.Dispatch(ctx, u.ID, domain.Notification{
			Kind: domain.NotificationKindSystem, Severity: domain.SeverityInfo,
			Title: "资讯解读已更新", BodyMD: body, Payload: payload,
		}, []string{"inapp"}); err != nil {
			log.Printf("news digest: notify user %s: %v", u.ID, err)
		}
	}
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
