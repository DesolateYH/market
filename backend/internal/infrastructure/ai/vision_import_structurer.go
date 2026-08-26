package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// ImageGenerator sends one image plus a prompt to a multimodal model.
type ImageGenerator interface {
	GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error)
}

type VisionImportStructurer struct {
	generator ImageGenerator
}

// The dispatcher, not OpenAIAnalyzer: wiring one provider in here was what made
// the importer gate itself on `provider == openai_compatible`, and on an ACP
// deployment that gate sent every screenshot to OCR without saying so.
func NewVisionImportStructurer() VisionImportStructurer {
	return NewVisionImportStructurerWithGenerator(NewImageAnalyzerDispatcher())
}

func NewVisionImportStructurerWithGenerator(generator ImageGenerator) VisionImportStructurer {
	return VisionImportStructurer{generator: generator}
}

const visionImportSystemPrompt = `你是一个严格的信息抽取器。只输出 JSON 数组，不输出 Markdown、解释或代码块。`

const visionImportUserPrompt = `这是基金持仓列表的截图，请逐行提取持仓。
每个元素字段为 name, amount, yesterday_gain, holding_gain。
name 是基金名称；amount 是“金额”（持有市值），不是昨日收益或持有收益。
无法确定的收益字段省略；顶部或底部被截断、看不全的行不要输出。`

// StructureImage reads one image. Slicing and per-slice error handling belong
// to the caller, so a single unreadable slice never sinks the whole import.
func (s VisionImportStructurer) StructureImage(ctx context.Context, img application.ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	if len(img.Bytes) == 0 {
		return []domain.ImportedHoldingDraft{}, nil
	}
	report, err := s.generator.GenerateFromImage(ctx, visionImportSystemPrompt, visionImportUserPrompt, img, config)
	if err != nil {
		return nil, err
	}
	var drafts []domain.ImportedHoldingDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(report)), &drafts); err != nil {
		return nil, fmt.Errorf("parse vision import JSON: %w", err)
	}
	return drafts, nil
}

func buildImageDataURL(img application.ImportImage) string {
	contentType := img.ContentType
	if contentType == "" {
		contentType = "image/png"
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(img.Bytes)
}
