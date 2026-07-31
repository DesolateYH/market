package application

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// Overlapping slices re-read the same rows by design; identical rows are the
// expected noise, not a finding worth showing the user.
func TestMergeImportDraftsDropsIdenticalDuplicates(t *testing.T) {
	got, warnings := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "中欧医疗创新股票C", Amount: 974.05},
		{Name: "中欧医疗创新股票C", Amount: 974.05},
		{Name: "华夏成长混合", Amount: 500},
	})
	if len(got) != 2 {
		t.Fatalf("expected 2 drafts, got %d: %+v", len(got), got)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", warnings)
	}
}

func TestMergeImportDraftsNormalizesNameBeforeComparing(t *testing.T) {
	got, _ := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "中欧医疗创新股票C", Amount: 974.05},
		{Name: " 中欧医疗创新股票C ", Amount: 974.05},
	})
	if len(got) != 1 {
		t.Fatalf("expected 1 draft, got %d: %+v", len(got), got)
	}
}

// Same fund, different amount means a cut damaged one of the readings — or the
// user really holds two share classes with the same name. Guessing between
// those would silently corrupt the number, so both rows survive and the user
// is told to pick.
func TestMergeImportDraftsKeepsConflictingAmountsAndWarns(t *testing.T) {
	got, warnings := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "易方达蓝筹精选混合", Amount: 1200},
		{Name: "易方达蓝筹精选混合", Amount: 120},
	})
	if len(got) != 2 {
		t.Fatalf("expected both rows kept, got %d: %+v", len(got), got)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", warnings)
	}
	if !strings.Contains(warnings[0], "易方达蓝筹精选混合") {
		t.Fatalf("warning should name the fund, got %q", warnings[0])
	}
}

func TestMergeImportDraftsWarnsOncePerFund(t *testing.T) {
	_, warnings := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "易方达蓝筹精选混合", Amount: 1200},
		{Name: "易方达蓝筹精选混合", Amount: 120},
		{Name: "易方达蓝筹精选混合", Amount: 12},
	})
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", warnings)
	}
}

// Nameless rows are counted and reported by the caller; swallowing them here
// would make that count wrong.
func TestMergeImportDraftsPassesNamelessRowsThrough(t *testing.T) {
	got, _ := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "", Amount: 100},
		{Name: "", Amount: 200},
	})
	if len(got) != 2 {
		t.Fatalf("expected nameless rows preserved, got %+v", got)
	}
}
