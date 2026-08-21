package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubAssistantPortfolios struct {
	books []domain.Portfolio
	err   error
}

func (s stubAssistantPortfolios) List(context.Context, string) ([]domain.Portfolio, error) {
	return s.books, s.err
}

type stubAssistantWatchlists struct {
	lists []domain.Watchlist
	err   error
}

func (s stubAssistantWatchlists) List(context.Context, string) ([]domain.Watchlist, error) {
	return s.lists, s.err
}

type stubAssistantAlerts struct {
	rules []domain.AlertRule
	err   error
}

func (s stubAssistantAlerts) ListRules(context.Context, string, string) ([]domain.AlertRule, error) {
	return s.rules, s.err
}

func indexService(books []domain.Portfolio, lists []domain.Watchlist, rules []domain.AlertRule) *AssistantService {
	return NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: books},
		Watchlists: stubAssistantWatchlists{lists: lists},
		Alerts:     stubAssistantAlerts{rules: rules},
	})
}

func assistantArchivedAt() time.Time { return time.Unix(1700000000, 0).UTC() }

func TestBuildIndexNamesTheBooksAndWhatTheyHold(t *testing.T) {
	idx := indexService(
		[]domain.Portfolio{{ID: "p1", Name: "主组合", Holdings: []domain.Holding{
			{Code: "110022"}, {Code: "600519"},
		}}},
		[]domain.Watchlist{{ID: "w1", Name: "候选池"}},
		[]domain.AlertRule{{ID: "a1", Name: "止损 -15%"}},
	).buildIndex(context.Background(), "u1")

	if len(idx.Books) != 1 || idx.Books[0].ID != "p1" || idx.Books[0].Name != "主组合" {
		t.Fatalf("books = %+v", idx.Books)
	}
	if len(idx.Books[0].Codes) != 2 {
		t.Fatalf("codes = %+v", idx.Books[0].Codes)
	}
	if len(idx.Watchlists) != 1 || idx.Watchlists[0] != "候选池" {
		t.Fatalf("watchlists = %+v", idx.Watchlists)
	}
	if len(idx.AlertRules) != 1 || idx.AlertRules[0].Name != "止损 -15%" {
		t.Fatalf("rules = %+v", idx.AlertRules)
	}
}

// 归档的账按定义就是没人在维护的，不接受新写入。放进索引等于邀请模型往里写。
func TestBuildIndexLeavesArchivedBooksOut(t *testing.T) {
	at := assistantArchivedAt()
	idx := indexService([]domain.Portfolio{
		{ID: "live", Name: "在用"},
		{ID: "done", Name: "退役", ArchivedAt: &at},
	}, nil, nil).buildIndex(context.Background(), "u1")

	if len(idx.Books) != 1 || idx.Books[0].ID != "live" {
		t.Fatalf("books = %+v", idx.Books)
	}
}

// 截断了就要说，否则模型会以为它看到的是全部。
func TestBuildIndexCapsTheCodesAndSaysSo(t *testing.T) {
	holdings := make([]domain.Holding, assistantIndexCodeCap+50)
	for i := range holdings {
		holdings[i] = domain.Holding{Code: string(rune('a'+i%26)) + "00000"}
	}
	idx := indexService([]domain.Portfolio{{ID: "p1", Name: "大账", Holdings: holdings}}, nil, nil).
		buildIndex(context.Background(), "u1")

	total := 0
	for _, b := range idx.Books {
		total += len(b.Codes)
	}
	if total > assistantIndexCodeCap {
		t.Fatalf("codes = %d, want at most %d", total, assistantIndexCodeCap)
	}
	if !idx.Truncated {
		t.Fatal("the index was truncated without saying so")
	}
}

// 索引是背景不是答案：任何一段读不出来只是少一点背景，不该让这一轮失败。
func TestBuildIndexSurvivesAFailedRead(t *testing.T) {
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{err: errors.New("db down")},
		Watchlists: stubAssistantWatchlists{err: errors.New("db down")},
		Alerts:     stubAssistantAlerts{err: errors.New("db down")},
	})
	idx := svc.buildIndex(context.Background(), "u1")
	if len(idx.Books) != 0 || len(idx.Watchlists) != 0 {
		t.Fatalf("index = %+v", idx)
	}
}

func TestBuildIndexWithNoPortsWired(t *testing.T) {
	idx := NewAssistantService(AssistantServiceArgs{}).buildIndex(context.Background(), "u1")
	if len(idx.Books) != 0 {
		t.Fatalf("index = %+v", idx)
	}
}
