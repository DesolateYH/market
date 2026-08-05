package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeSectorPickAI struct {
	draft domain.SectorPickDraft
	err   error
	calls int
	last  domain.SectorPickInput
}

func (f *fakeSectorPickAI) PickSectors(_ context.Context, in domain.SectorPickInput, _ domain.AIConfig) (domain.SectorPickDraft, error) {
	f.calls++
	f.last = in
	return f.draft, f.err
}

func explorerWith(ai *fakeSectorPickAI, quotes map[string]domain.AssetQuote, byKeyword map[string][]domain.FundMatchCandidate) *SectorExplorer {
	return NewSectorExplorer(SectorExplorerArgs{
		AI: ai,
		Shortlist: IndustryShortlistBuilder{
			Candidates: &fakeCandidateSource{byKeyword: byKeyword},
			Quotes:     &fakeIndustryQuotes{byCode: quotes},
		},
	})
}

func TestExploreSkipsAIWhenEverySectorIsCovered(t *testing.T) {
	positions := make([]domain.CurrentPosition, 0, len(domain.Industries()))
	for _, ind := range domain.Industries() {
		positions = append(positions, domain.CurrentPosition{Code: ind.Key, Name: ind.Keywords[0] + "基金", Amount: 100})
	}
	ai := &fakeSectorPickAI{}
	groups, warnings := explorerWith(ai, nil, nil).Explore(context.Background(), positions, nil, domain.AIConfig{})
	if ai.calls != 0 {
		t.Fatal("没有未覆盖行业时不应调用 AI")
	}
	if len(groups) != 0 || len(warnings) != 0 {
		t.Fatalf("应安静返回空，实际 groups=%d warnings=%v", len(groups), warnings)
	}
}

func TestExploreDegradesWhenAIFails(t *testing.T) {
	ai := &fakeSectorPickAI{err: errors.New("boom")}
	groups, warnings := explorerWith(ai, nil, nil).Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 0 {
		t.Fatal("AI 失败不应产出候选")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "未做新领域探索") {
		t.Fatalf("应降级并说明原因，实际 %v", warnings)
	}
}

func TestExploreDropsUnknownKeys(t *testing.T) {
	ai := &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{
		{Key: "buchunzai", Reason: "编的"},
		{Key: "yiyao", Reason: "资金回流"},
	}}}
	explorer := explorerWith(ai,
		map[string]domain.AssetQuote{"000001": {Code: "000001", Name: "医药基金"}},
		map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}})
	groups, warnings := explorer.Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 1 || groups[0].IndustryKey != "yiyao" {
		t.Fatalf("非法 key 应被丢弃，实际 %+v", groups)
	}
	if groups[0].PickReason != "资金回流" {
		t.Fatalf("应带上 AI 的选择理由，实际 %q", groups[0].PickReason)
	}
	var dropped bool
	for _, warning := range warnings {
		if strings.Contains(warning, "buchunzai") {
			dropped = true
		}
	}
	if !dropped {
		t.Fatalf("丢弃非法 key 要出 warning，实际 %v", warnings)
	}
}

func TestExploreCapsAtTwoSectors(t *testing.T) {
	ai := &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{
		{Key: "yiyao"}, {Key: "keji"}, {Key: "junkong"},
	}}}
	explorer := explorerWith(ai,
		map[string]domain.AssetQuote{"000001": {Code: "000001", Name: "基金"}},
		map[string][]domain.FundMatchCandidate{
			"医药": {{Code: "000001"}}, "科技": {{Code: "000001"}}, "军工": {{Code: "000001"}},
		})
	groups, _ := explorer.Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) > 2 {
		t.Fatalf("最多探索 2 个行业，实际 %d", len(groups))
	}
}

func TestExploreWarnsWhenSectorHasNoCandidates(t *testing.T) {
	ai := &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{{Key: "yiyao"}}}}
	groups, warnings := explorerWith(ai, nil, nil).Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 0 {
		t.Fatal("拿不到候选不应产出空组")
	}
	var warned bool
	for _, warning := range warnings {
		if strings.Contains(warning, "医药医疗") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("拿不到候选要出 warning，实际 %v", warnings)
	}
}

func TestExploreTellsTheAIWhatIsAlreadyCovered(t *testing.T) {
	ai := &fakeSectorPickAI{}
	explorerWith(ai, nil, nil).Explore(context.Background(),
		[]domain.CurrentPosition{{Code: "001", Name: "国泰CES半导体芯片ETF联接A", Amount: 100}}, nil, domain.AIConfig{})
	if len(ai.last.CoveredLabels) != 1 || ai.last.CoveredLabels[0] != "半导体/芯片" {
		t.Fatalf("已覆盖领域未传给 AI：%+v", ai.last.CoveredLabels)
	}
	for _, ind := range ai.last.Uncovered {
		if ind.Key == "bandaoti" {
			t.Fatal("已覆盖的行业不应出现在候选里")
		}
	}
}

// A nil explorer is how a caller says "no exploration configured"; it must not
// be a nil-pointer dereference at the call site.
func TestNilExplorerIsSafe(t *testing.T) {
	var explorer *SectorExplorer
	groups, warnings := explorer.Explore(context.Background(), nil, nil, domain.AIConfig{})
	if len(groups) != 0 || len(warnings) != 0 {
		t.Fatalf("nil explorer 应安静返回空，实际 %v %v", groups, warnings)
	}
}
