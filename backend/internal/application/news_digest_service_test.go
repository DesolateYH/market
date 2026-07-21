package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeDigestNews struct{ items []domain.NewsItem }

func (f fakeDigestNews) RecentNews(_ context.Context, _ int) ([]domain.NewsItem, error) {
	return f.items, nil
}

type fakeDigestRepo struct {
	inserted []domain.NewsDigest
	latest   *domain.NewsDigest
}

func (f *fakeDigestRepo) Insert(_ context.Context, d domain.NewsDigest) error {
	f.inserted = append(f.inserted, d)
	return nil
}
func (f *fakeDigestRepo) Latest(_ context.Context) (domain.NewsDigest, bool, error) {
	if f.latest == nil {
		return domain.NewsDigest{}, false, nil
	}
	return *f.latest, true, nil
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
