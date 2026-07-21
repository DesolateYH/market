package repository

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newDigestTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return conn
}

func TestNewsDigestRepository_InsertLatestList(t *testing.T) {
	db := newDigestTestDB(t)
	repo := NewNewsDigestRepository(db)
	ctx := context.Background()

	// 空表时 Latest 返回 found=false
	if _, found, err := repo.Latest(ctx); err != nil || found {
		t.Fatalf("empty Latest: found=%v err=%v", found, err)
	}

	d1 := domain.NewsDigest{
		ID: "d1", WindowFrom: 100, WindowTo: 200, ArticleCount: 3,
		Summary: "摘要1", Status: domain.DigestStatusCompleted,
		Industries: []domain.IndustryImpact{{
			Industry: "半导体", Sentiment: domain.SentimentPositive,
			Impact: "国产替代加速", Articles: []string{"某利好新闻"},
		}},
		Warnings: []string{}, CreatedAt: time.Unix(1000, 0),
	}
	d2 := d1
	d2.ID = "d2"
	d2.Summary = "摘要2"
	d2.CreatedAt = time.Unix(2000, 0)

	if err := repo.Insert(ctx, d1); err != nil {
		t.Fatalf("insert d1: %v", err)
	}
	if err := repo.Insert(ctx, d2); err != nil {
		t.Fatalf("insert d2: %v", err)
	}

	got, found, err := repo.Latest(ctx)
	if err != nil || !found {
		t.Fatalf("Latest: found=%v err=%v", found, err)
	}
	if got.ID != "d2" {
		t.Errorf("Latest ID = %q, want d2", got.ID)
	}
	if len(got.Industries) != 1 || got.Industries[0].Industry != "半导体" {
		t.Errorf("industries round-trip failed: %+v", got.Industries)
	}

	list, err := repo.ListRecent(ctx, 10)
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(list) != 2 || list[0].ID != "d2" {
		t.Errorf("ListRecent order wrong: %+v", list)
	}
}

func TestNewsDigestRepository_Prune(t *testing.T) {
	db := newDigestTestDB(t)
	repo := NewNewsDigestRepository(db)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		d := domain.NewsDigest{
			ID: string(rune('a' + i)), Status: domain.DigestStatusCompleted,
			Warnings: []string{}, Industries: []domain.IndustryImpact{},
			CreatedAt: time.Unix(int64(1000+i), 0),
		}
		if err := repo.Insert(ctx, d); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	removed, err := repo.Prune(ctx, 2) // 仅保留最近 2 条
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if removed != 3 {
		t.Errorf("Prune removed = %d, want 3", removed)
	}
	list, _ := repo.ListRecent(ctx, 10)
	if len(list) != 2 {
		t.Errorf("after prune len = %d, want 2", len(list))
	}
}
