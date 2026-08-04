package domain

import (
	"strings"
	"testing"
)

func TestIndustriesNonEmptyAndUniqueKeys(t *testing.T) {
	all := Industries()
	if len(all) < 10 {
		t.Fatalf("expected >=10 industries, got %d", len(all))
	}
	seen := map[string]bool{}
	for _, ind := range all {
		if ind.Key == "" || ind.Label == "" || len(ind.Keywords) == 0 {
			t.Fatalf("industry missing fields: %+v", ind)
		}
		if seen[ind.Key] {
			t.Fatalf("duplicate industry key %q", ind.Key)
		}
		seen[ind.Key] = true
	}
}

func TestFindIndustry(t *testing.T) {
	ind, ok := FindIndustry("baijiu")
	if !ok || ind.Key != "baijiu" {
		t.Fatalf("expected to find baijiu, got %+v ok=%v", ind, ok)
	}
	if _, ok := FindIndustry("does-not-exist"); ok {
		t.Fatal("expected not found for unknown key")
	}
}

func TestScoreCandidatesOrdersByCompositeScore(t *testing.T) {
	cands := []IndustryCurationCandidate{
		{Code: "low", Return1Y: -20, Return6M: -10, Return3M: -5, RankInCategory: 90, CategoryTotal: 100, ManagerStar: 1, ScaleYi: 0.2},
		{Code: "high", Return1Y: 50, Return6M: 30, Return3M: 15, RankInCategory: 1, CategoryTotal: 100, ManagerStar: 5, ScaleYi: 10},
		{Code: "mid", Return1Y: 10, Return6M: 5, Return3M: 2, RankInCategory: 50, CategoryTotal: 100, ManagerStar: 3, ScaleYi: 50},
	}
	scored := ScoreCandidates(cands)
	if len(scored) != 3 {
		t.Fatalf("expected 3, got %d", len(scored))
	}
	if scored[0].Code != "high" || scored[1].Code != "mid" || scored[2].Code != "low" {
		t.Fatalf("unexpected order: %s,%s,%s", scored[0].Code, scored[1].Code, scored[2].Code)
	}
	if !(scored[0].Score > scored[1].Score && scored[1].Score > scored[2].Score) {
		t.Fatalf("scores not strictly descending: %v", []float64{scored[0].Score, scored[1].Score, scored[2].Score})
	}
}

func TestScoreCandidatesEmptyAndMissingData(t *testing.T) {
	if got := ScoreCandidates(nil); len(got) != 0 {
		t.Fatalf("expected empty for nil, got %d", len(got))
	}
	scored := ScoreCandidates([]IndustryCurationCandidate{{Code: "x"}})
	if len(scored) != 1 {
		t.Fatalf("expected 1, got %d", len(scored))
	}
	if scored[0].Score < 0 || scored[0].Score > 1 {
		t.Fatalf("score out of [0,1] range: %v", scored[0].Score)
	}
}

func TestBuildIndustryPicksWhitelistsCodes(t *testing.T) {
	cands := []IndustryCurationCandidate{
		{Code: "161725", Name: "白酒A", Score: 0.9},
		{Code: "110011", Name: "基金B", Score: 0.5},
	}
	draft := IndustryCurationDraft{
		Picks: []IndustryCurationDraftPick{
			{Code: "161725", Reason: "龙头", RiskNote: "单一行业波动", PositionNote: "未追高"},
			{Code: "999999", Reason: "编造", RiskNote: "x", PositionNote: "未追高"},
			{Code: "", Reason: "空", RiskNote: "y", PositionNote: "未追高"},
		},
		Report: "报告",
	}
	picks, warnings := BuildIndustryPicks(cands, draft)
	if len(picks) != 1 || picks[0].Code != "161725" || picks[0].Name != "白酒A" || picks[0].Position != 0 {
		t.Fatalf("unexpected picks: %+v", picks)
	}
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings, got %d: %v", len(warnings), warnings)
	}
}

func TestBuildIndustryPicksWarnsOnDuplicate(t *testing.T) {
	cands := []IndustryCurationCandidate{{Code: "161725", Name: "白酒A", Score: 0.9}}
	draft := IndustryCurationDraft{Picks: []IndustryCurationDraftPick{
		{Code: "161725", Reason: "一次", RiskNote: "x", PositionNote: "未追高"},
		{Code: "161725", Reason: "重复", RiskNote: "y", PositionNote: "未追高"},
	}}
	picks, warnings := BuildIndustryPicks(cands, draft)
	if len(picks) != 1 {
		t.Fatalf("expected 1 pick after de-dup, got %d", len(picks))
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 duplicate warning, got %d: %v", len(warnings), warnings)
	}
}

// 位置判断 (the borrowed research discipline: "今天涨了不构成买入理由") rides
// on the pick as its own field so its absence is machine-checkable, and the
// deterministic drawdown metric it rests on travels with it for the UI.
func TestBuildIndustryPicksCarriesPositionNoteAndDrawdown(t *testing.T) {
	dd := -12.5
	cands := []IndustryCurationCandidate{{Code: "161725", Name: "白酒A", Score: 0.9, DrawdownFromRecentHighPct: &dd}}
	draft := IndustryCurationDraft{Picks: []IndustryCurationDraftPick{
		{Code: "161725", Reason: "龙头", RiskNote: "波动", PositionNote: "  距近期高点回撤 12.5%，未追高  "},
	}}
	picks, warnings := BuildIndustryPicks(cands, draft)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if picks[0].PositionNote != "距近期高点回撤 12.5%，未追高" {
		t.Fatalf("position note not trimmed/mapped: %q", picks[0].PositionNote)
	}
	if picks[0].DrawdownFromRecentHighPct == nil || *picks[0].DrawdownFromRecentHighPct != -12.5 {
		t.Fatalf("drawdown not carried: %+v", picks[0].DrawdownFromRecentHighPct)
	}
}

// The entry net value is the divisor of every future backtest, so it has to
// survive the AI round-trip on the pick itself.
func TestBuildIndustryPicksCarriesTheEntryNetValue(t *testing.T) {
	nav := 2.1890
	cands := []IndustryCurationCandidate{
		{Code: "161725", Name: "白酒A", Score: 0.9, EntryNav: &nav, EntryNavDate: "2026-07-21"},
		{Code: "110011", Name: "基金B", Score: 0.8},
	}
	draft := IndustryCurationDraft{Picks: []IndustryCurationDraftPick{
		{Code: "161725", Reason: "龙头", RiskNote: "波动", PositionNote: "未追高"},
		{Code: "110011", Reason: "分散", RiskNote: "波动", PositionNote: "未追高"},
	}}
	picks, _ := BuildIndustryPicks(cands, draft)
	if len(picks) != 2 {
		t.Fatalf("expected 2 picks, got %d", len(picks))
	}
	if picks[0].EntryNav == nil || *picks[0].EntryNav != 2.1890 || picks[0].EntryNavDate != "2026-07-21" {
		t.Fatalf("entry net value not carried: %+v @ %q", picks[0].EntryNav, picks[0].EntryNavDate)
	}
	// A candidate whose net value could not be read must stay unknown. A 0 would
	// be divided into later and report an infinite return.
	if picks[1].EntryNav != nil {
		t.Fatalf("unknown entry net value became %v", *picks[1].EntryNav)
	}
}

func TestBuildIndustryPicksWarnsWhenPositionNoteMissing(t *testing.T) {
	cands := []IndustryCurationCandidate{{Code: "161725", Name: "白酒A", Score: 0.9}}
	draft := IndustryCurationDraft{Picks: []IndustryCurationDraftPick{
		{Code: "161725", Reason: "龙头", RiskNote: "波动", PositionNote: "   "},
	}}
	picks, warnings := BuildIndustryPicks(cands, draft)
	if len(picks) != 1 {
		t.Fatalf("the pick itself must survive (its metrics are real): %+v", picks)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "位置判断") {
		t.Fatalf("expected a missing-位置判断 warning, got %v", warnings)
	}
}

// A candidate whose performance block failed to load carries 0 for every
// return. In a sector that is down across the board, 0 is the MAX of the
// sample, so min-max normalisation handed it 1.0 on all three return factors —
// 0.70 of the score for free — and it outranked every real candidate. The user
// then saw a fund with no visible returns recommended first, and it displaced a
// genuine one from the shortlist.
func TestScoreCandidatesDoesNotRewardMissingReturns(t *testing.T) {
	scored := ScoreCandidates([]IndustryCurationCandidate{
		{Code: "NODATA", Name: "数据缺失"}, // all zeros
		{Code: "BEST", Name: "跌得最少", Return1Y: -5, Return6M: -4, Return3M: -3},
		{Code: "WORST", Name: "跌得最多", Return1Y: -20, Return6M: -18, Return3M: -15},
	})

	if scored[0].Code == "NODATA" {
		t.Fatalf("a candidate with no return data ranked first: %+v", scored)
	}
	if scored[0].Code != "BEST" {
		t.Fatalf("best candidate = %q, want BEST", scored[0].Code)
	}
	// It should sit between the two, not above both.
	var nodata, best, worst float64
	for _, c := range scored {
		switch c.Code {
		case "NODATA":
			nodata = c.Score
		case "BEST":
			best = c.Score
		case "WORST":
			worst = c.Score
		}
	}
	if nodata > best {
		t.Fatalf("missing data (%v) scored above real data (%v)", nodata, best)
	}
	if nodata < worst {
		t.Fatalf("missing data (%v) scored below the worst real candidate (%v)", nodata, worst)
	}
}

func TestScoreCandidatesStillRanksAFullSet(t *testing.T) {
	scored := ScoreCandidates([]IndustryCurationCandidate{
		{Code: "A", Return1Y: 10, Return6M: 8, Return3M: 6},
		{Code: "B", Return1Y: 20, Return6M: 15, Return3M: 12},
	})
	if scored[0].Code != "B" {
		t.Fatalf("ranking broke for a complete set: %+v", scored)
	}
}
