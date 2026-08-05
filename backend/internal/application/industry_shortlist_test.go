package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func TestShortlistTruncatesToKeepLimit(t *testing.T) {
	src := &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{
		"医药": {{Code: "000001"}, {Code: "000002"}, {Code: "000003"}},
	}}
	quotes := &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{
		"000001": {Code: "000001", Name: "A", Performance: &domain.FundPerformance{Return1Y: 30}},
		"000002": {Code: "000002", Name: "B", Performance: &domain.FundPerformance{Return1Y: 20}},
		"000003": {Code: "000003", Name: "C", Performance: &domain.FundPerformance{Return1Y: 10}},
	}}
	builder := IndustryShortlistBuilder{Candidates: src, Quotes: quotes}
	got := builder.Shortlist(context.Background(), domain.Industry{Key: "yiyao", Keywords: []string{"医药"}}, "", 3, 2)
	if len(got) != 2 {
		t.Fatalf("keepLimit=2 应只留 2 只，实际 %d", len(got))
	}
	if got[0].Code != "000001" {
		t.Fatalf("应按评分降序，实际第一名 %s", got[0].Code)
	}
}

func TestShortlistCarriesTodayChangePct(t *testing.T) {
	src := &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}}}
	quotes := &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{
		"000001": {Code: "000001", Name: "A", EstimateGrowth: "2.35"},
	}}
	got := IndustryShortlistBuilder{Candidates: src, Quotes: quotes}.
		Shortlist(context.Background(), domain.Industry{Key: "yiyao", Keywords: []string{"医药"}}, "", 5, 5)
	if len(got) != 1 || got[0].TodayChangePct == nil {
		t.Fatalf("候选应带上当日涨跌幅，实际 %+v", got)
	}
	if *got[0].TodayChangePct != 2.35 {
		t.Fatalf("当日涨跌幅应为 2.35，实际 %v", *got[0].TodayChangePct)
	}
}

func TestShortlistReturnsEmptyWhenSourceFails(t *testing.T) {
	got := IndustryShortlistBuilder{Candidates: &fakeCandidateSource{}, Quotes: &fakeIndustryQuotes{}}.
		Shortlist(context.Background(), domain.Industry{Key: "yiyao", Keywords: []string{"医药"}}, "", 5, 5)
	if len(got) != 0 {
		t.Fatalf("没有候选时应返回空，实际 %d", len(got))
	}
}
