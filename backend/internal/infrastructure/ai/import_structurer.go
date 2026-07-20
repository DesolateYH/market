package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

type TextGenerator interface {
	GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error)
}

type ImportStructurer struct {
	generator TextGenerator
}

func NewImportStructurer() ImportStructurer {
	return NewImportStructurerWithAnalyzer(NewAnalyzerDispatcher())
}

func NewImportStructurerWithAnalyzer(generator TextGenerator) ImportStructurer {
	return ImportStructurer{generator: generator}
}

func (s ImportStructurer) Structure(ctx context.Context, ocrText string, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	if strings.TrimSpace(ocrText) == "" {
		return []domain.ImportedHoldingDraft{}, nil
	}
	systemPrompt := `你是一个严格的信息抽取器。只输出 JSON 数组，不输出 Markdown、解释或代码块。`
	userPrompt := `请从下面的 OCR 文本中提取基金持仓。
每个元素字段为 name, amount, yesterday_gain, holding_gain, raw_text。
amount 是“金额”，不是昨日收益或持有收益；无法确定的收益字段省略；无法确定名称或金额的行不要输出。
OCR 文本:
` + ocrText

	report, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return nil, err
	}
	var drafts []domain.ImportedHoldingDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(report)), &drafts); err != nil {
		return nil, fmt.Errorf("parse import JSON: %w", err)
	}
	return drafts, nil
}
