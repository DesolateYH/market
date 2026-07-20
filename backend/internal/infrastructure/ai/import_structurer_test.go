package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeImportAnalyzer struct {
	report string
	err    error
}

func (f fakeImportAnalyzer) GenerateText(context.Context, string, string, domain.AIConfig) (string, error) {
	return f.report, f.err
}

func TestImportStructurerParsesJSON(t *testing.T) {
	s := NewImportStructurerWithAnalyzer(fakeImportAnalyzer{report: `[
		{"name":"鹏华新能源汽车主题混合C","amount":1503.04,"yesterday_gain":-26.25,"holding_gain":-169.32},
		{"name":"中欧医疗创新股票C","amount":974.05}
	]`})
	got, err := s.Structure(context.Background(), "ocr text", domain.AIConfig{Provider: domain.AIProviderACP})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "鹏华新能源汽车主题混合C" || got[0].Amount != 1503.04 {
		t.Fatalf("unexpected drafts: %+v", got)
	}
	if got[0].YesterdayGain != -26.25 || got[0].HoldingGain != -169.32 {
		t.Fatalf("unexpected gains: %+v", got[0])
	}
}

func TestImportStructurerRejectsNonJSON(t *testing.T) {
	s := NewImportStructurerWithAnalyzer(fakeImportAnalyzer{report: `不是 JSON`})
	if _, err := s.Structure(context.Background(), "ocr text", domain.AIConfig{}); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestImportStructurerToleratesCodeFence(t *testing.T) {
	fenced := "```json\n[{\"name\":\"华夏成长混合\",\"amount\":500}]\n```"
	s := NewImportStructurerWithAnalyzer(fakeImportAnalyzer{report: fenced})
	got, err := s.Structure(context.Background(), "ocr text", domain.AIConfig{})
	if err != nil {
		t.Fatalf("Structure: %v", err)
	}
	if len(got) != 1 || got[0].Name != "华夏成长混合" || got[0].Amount != 500 {
		t.Fatalf("unexpected drafts: %+v", got)
	}
}
