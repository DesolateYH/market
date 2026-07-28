package application

import (
	"context"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeDigestNews struct{ items []domain.NewsItem }

func (f fakeDigestNews) RecentNews(_ context.Context, _ int) ([]domain.NewsItem, error) {
	return f.items, nil
}

type fakeDigestRepo struct {
	mu              sync.Mutex
	inserted        []domain.NewsDigest
	latest          *domain.NewsDigest
	latestCompleted *domain.NewsDigest
}

func (f *fakeDigestRepo) Insert(_ context.Context, d domain.NewsDigest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserted = append(f.inserted, d)
	return nil
}
func (f *fakeDigestRepo) Latest(_ context.Context) (domain.NewsDigest, bool, error) {
	if f.latest == nil {
		return domain.NewsDigest{}, false, nil
	}
	return *f.latest, true, nil
}
func (f *fakeDigestRepo) LatestCompleted(_ context.Context) (domain.NewsDigest, bool, error) {
	if f.latestCompleted == nil {
		return domain.NewsDigest{}, false, nil
	}
	return *f.latestCompleted, true, nil
}
func (f *fakeDigestRepo) ListRecent(_ context.Context, _ int) ([]domain.NewsDigest, error) {
	return f.inserted, nil
}
func (f *fakeDigestRepo) Prune(_ context.Context, _ int) (int64, error) { return 0, nil }

type fakeDigestAI struct {
	draft domain.NewsDigestDraft
	err   error
}

func (f fakeDigestAI) Summarize(_ context.Context, _ []domain.NewsItem, _ domain.AIConfig) (domain.NewsDigestDraft, error) {
	return f.draft, f.err
}

type fakeDigestConfig struct{ cfg domain.AIConfig }

func (f fakeDigestConfig) GetDigestAIConfig(_ context.Context) (domain.AIConfig, error) {
	return f.cfg, nil
}

func validDigestConfig() domain.AIConfig {
	return domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, BaseURL: "x", APIKey: "k", ModelName: "m"}
}

func newDigestService(news DigestNewsSource, repo DigestRepo, ai DigestAI, cfg DigestAIConfigSource) *NewsDigestService {
	return NewNewsDigestService(NewsDigestServiceArgs{
		News: news, Digests: repo, AI: ai, Config: cfg,
		Now: func() time.Time { return time.Unix(10000, 0) },
	})
}

func TestNewsDigestService_Generate_Success(t *testing.T) {
	news := fakeDigestNews{items: []domain.NewsItem{
		{Title: "利好新闻", PublishedAt: 9000},
	}}
	repo := &fakeDigestRepo{}
	ai := fakeDigestAI{draft: domain.NewsDigestDraft{
		Summary:    "今日摘要",
		Industries: []domain.IndustryImpact{{Industry: "半导体", Sentiment: domain.SentimentPositive, Impact: "x"}},
	}}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})

	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if id == "" || len(repo.inserted) != 1 {
		t.Fatalf("expected 1 inserted digest, got %d", len(repo.inserted))
	}
	d := repo.inserted[0]
	if d.Status != domain.DigestStatusCompleted || d.ArticleCount != 1 || d.Summary != "今日摘要" {
		t.Errorf("digest wrong: %+v", d)
	}
}

func TestNewsDigestService_Generate_SkipWhenNoConfig(t *testing.T) {
	svc := newDigestService(fakeDigestNews{}, &fakeDigestRepo{}, fakeDigestAI{}, fakeDigestConfig{cfg: domain.AIConfig{}})
	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("expected nil err on missing config, got %v", err)
	}
	if id != "" {
		t.Errorf("expected empty id (skipped), got %q", id)
	}
}

func TestNewsDigestService_Generate_SkipWhenNoNewArticles(t *testing.T) {
	repo := &fakeDigestRepo{}
	svc := newDigestService(fakeDigestNews{items: nil}, repo, fakeDigestAI{}, fakeDigestConfig{cfg: validDigestConfig()})
	id, err := svc.Generate(context.Background())
	if err != nil || id != "" || len(repo.inserted) != 0 {
		t.Fatalf("expected skip on empty news: id=%q err=%v inserted=%d", id, err, len(repo.inserted))
	}
}

func TestNewsDigestService_Generate_PersistsFailedOnAIError(t *testing.T) {
	repo := &fakeDigestRepo{}
	ai := fakeDigestAI{err: context.DeadlineExceeded}
	svc := newDigestService(fakeDigestNews{items: []domain.NewsItem{{Title: "x", PublishedAt: 9000}}}, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})
	_, err := svc.Generate(context.Background())
	if err == nil {
		t.Fatal("expected error from AI")
	}
	if len(repo.inserted) != 1 || repo.inserted[0].Status != domain.DigestStatusFailed {
		t.Errorf("expected one failed digest persisted, got %+v", repo.inserted)
	}
}

func TestNewsDigestService_Latest_SkipsFailedRow(t *testing.T) {
	failed := domain.NewsDigest{ID: "fail1", Status: domain.DigestStatusFailed, WindowTo: 9000}
	completed := domain.NewsDigest{ID: "ok1", Status: domain.DigestStatusCompleted, WindowTo: 8000}
	repo := &fakeDigestRepo{latest: &failed, latestCompleted: &completed}
	svc := newDigestService(fakeDigestNews{}, repo, fakeDigestAI{}, fakeDigestConfig{cfg: validDigestConfig()})

	got, found, err := svc.Latest(context.Background())
	if err != nil || !found {
		t.Fatalf("Latest: found=%v err=%v", found, err)
	}
	if got.ID != "ok1" {
		t.Errorf("Latest() = %q, want the last completed digest (ok1), not the failed one", got.ID)
	}
}

func TestNewsDigestService_Generate_WindowResumesFromLastCompleted(t *testing.T) {
	// 最新一条是 failed（WindowTo=9500），但上一条 completed 的 WindowTo=9000。
	// 窗口应从 completed 的 WindowTo 恢复，这样 failed 行未覆盖的文章（9000,9500]会被重试。
	failed := domain.NewsDigest{ID: "fail1", Status: domain.DigestStatusFailed, WindowTo: 9500}
	completed := domain.NewsDigest{ID: "ok1", Status: domain.DigestStatusCompleted, WindowTo: 9000}
	repo := &fakeDigestRepo{latest: &failed, latestCompleted: &completed}
	news := fakeDigestNews{items: []domain.NewsItem{
		{Title: "应被重试的文章", PublishedAt: 9200},
	}}
	ai := fakeDigestAI{draft: domain.NewsDigestDraft{Summary: "摘要"}}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})

	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if id == "" || len(repo.inserted) != 1 {
		t.Fatalf("expected the retried article to produce a new digest, got inserted=%+v", repo.inserted)
	}
	if repo.inserted[0].ArticleCount != 1 {
		t.Errorf("ArticleCount = %d, want 1 (article at 9200 not skipped)", repo.inserted[0].ArticleCount)
	}
}

type fakeDigestUsers struct{ users []domain.User }

func (f fakeDigestUsers) ListAll(_ context.Context) ([]domain.User, error) {
	return f.users, nil
}

type fakeDigestNotifier struct {
	dispatched []struct {
		UserID string
		Title  string
	}
}

func (f *fakeDigestNotifier) Dispatch(_ context.Context, userID string, n domain.Notification, _ []string) (string, error) {
	f.dispatched = append(f.dispatched, struct {
		UserID string
		Title  string
	}{userID, n.Title})
	return "n1", nil
}

func TestNewsDigestService_Generate_NotifiesAllUsers(t *testing.T) {
	news := fakeDigestNews{items: []domain.NewsItem{{Title: "利好新闻", PublishedAt: 9000}}}
	repo := &fakeDigestRepo{}
	ai := fakeDigestAI{draft: domain.NewsDigestDraft{Summary: "今日摘要"}}
	notifier := &fakeDigestNotifier{}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})
	svc.users = fakeDigestUsers{users: []domain.User{{ID: "u1"}, {ID: "u2"}}}
	svc.notifier = notifier

	if _, err := svc.Generate(context.Background()); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(notifier.dispatched) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(notifier.dispatched))
	}
	if notifier.dispatched[0].UserID != "u1" || notifier.dispatched[1].UserID != "u2" {
		t.Errorf("unexpected recipients: %+v", notifier.dispatched)
	}
	if notifier.dispatched[0].Title == "" {
		t.Error("expected a notification title")
	}
}

// blockingDigestAI blocks inside Summarize until release is closed, and signals
// each entry on entered — lets a test hold one Generate "in flight".
type blockingDigestAI struct {
	entered chan struct{}
	release chan struct{}
	draft   domain.NewsDigestDraft
}

func (a *blockingDigestAI) Summarize(_ context.Context, _ []domain.NewsItem, _ domain.AIConfig) (domain.NewsDigestDraft, error) {
	a.entered <- struct{}{}
	<-a.release
	return a.draft, nil
}

func TestNewsDigestService_Generate_SkipsConcurrentRun(t *testing.T) {
	news := fakeDigestNews{items: []domain.NewsItem{{Title: "x", PublishedAt: 9000}}}
	repo := &fakeDigestRepo{}
	notifier := &fakeDigestNotifier{}
	ai := &blockingDigestAI{entered: make(chan struct{}, 1), release: make(chan struct{}), draft: domain.NewsDigestDraft{Summary: "s"}}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})
	svc.users = fakeDigestUsers{users: []domain.User{{ID: "u1"}}}
	svc.notifier = notifier

	// Run A acquires the generation lock and parks inside Summarize.
	done := make(chan struct{})
	go func() {
		_, _ = svc.Generate(context.Background())
		close(done)
	}()
	<-ai.entered // A is now holding genMu, inside Summarize

	// Run B fires while A is in flight; TryLock must fail so it skips entirely
	// (empty id, no AI call, no insert) rather than producing a second digest.
	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("concurrent Generate errored: %v", err)
	}
	if id != "" {
		t.Errorf("concurrent Generate should skip and return an empty id, got %q", id)
	}

	close(ai.release) // let A finish
	<-done

	if len(repo.inserted) != 1 {
		t.Fatalf("concurrent Generate must produce exactly 1 digest, got %d", len(repo.inserted))
	}
	if len(notifier.dispatched) != 1 {
		t.Fatalf("concurrent Generate must not double-notify users, got %d dispatches", len(notifier.dispatched))
	}
}

func TestNewsDigestService_Generate_NoNotifyOnAIFailure(t *testing.T) {
	repo := &fakeDigestRepo{}
	notifier := &fakeDigestNotifier{}
	svc := newDigestService(fakeDigestNews{items: []domain.NewsItem{{Title: "x", PublishedAt: 9000}}}, repo, fakeDigestAI{err: context.DeadlineExceeded}, fakeDigestConfig{cfg: validDigestConfig()})
	svc.users = fakeDigestUsers{users: []domain.User{{ID: "u1"}}}
	svc.notifier = notifier

	if _, err := svc.Generate(context.Background()); err == nil {
		t.Fatal("expected AI error")
	}
	if len(notifier.dispatched) != 0 {
		t.Fatalf("failed digest must not notify, got %d", len(notifier.dispatched))
	}
}

// The digest cron and the news fetcher run on different clocks: an article
// published just before a digest but fetched just after it fell into a gap —
// too old for the next window (whose cursor is the previous digest's run time)
// and not yet in the database during the previous one.
func TestDigestIncludesAnArticleFetchedAfterThePreviousRun(t *testing.T) {
	const previousRun = 9000
	news := fakeDigestNews{items: []domain.NewsItem{{
		Title: "盘中快讯",
		// Published before the last digest ran, fetched after it.
		PublishedAt: previousRun - 300,
		FetchedAt:   previousRun + 600,
	}}}
	repo := &fakeDigestRepo{latestCompleted: &domain.NewsDigest{
		ID: "d0", Status: domain.DigestStatusCompleted, WindowTo: previousRun,
	}}
	ai := fakeDigestAI{draft: domain.NewsDigestDraft{Summary: "摘要"}}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})

	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if id == "" {
		t.Fatal("the article was skipped, so it would never appear in any digest")
	}
}

func TestDigestStillSkipsAnArticleAlreadyCovered(t *testing.T) {
	const previousRun = 9000
	news := fakeDigestNews{items: []domain.NewsItem{{
		Title: "旧闻", PublishedAt: previousRun - 3600, FetchedAt: previousRun - 3000,
	}}}
	repo := &fakeDigestRepo{latestCompleted: &domain.NewsDigest{
		ID: "d0", Status: domain.DigestStatusCompleted, WindowTo: previousRun,
	}}
	ai := fakeDigestAI{draft: domain.NewsDigestDraft{Summary: "摘要"}}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})

	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if id != "" {
		t.Fatal("an article fetched before the last digest was already covered")
	}
}
