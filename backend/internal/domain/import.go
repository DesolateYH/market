package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidOCRConfig = errors.New("OCR 配置无效")

type OCRProvider string

const OCRProviderTencentCloud OCRProvider = "tencent_cloud"

type OCRConfig struct {
	Provider  OCRProvider `json:"provider"`
	SecretID  string      `json:"secret_id"`
	SecretKey string      `json:"secret_key"`
	Region    string      `json:"region"`
	// AllowFallback lets a failed vision reading be retried with OCR instead of
	// failing the import. Off by default, and deliberately so: OCR flattens the
	// holdings table into bare text lines, so the model has to guess which amount
	// belongs to which fund, and the result looks exactly like a good one — rows,
	// names, plausible totals, nothing on screen saying where the numbers came
	// from. A confidently wrong holdings list is worse than a failed import,
	// which is one tap from a retry with the screenshot still on the server.
	//
	// A model that cannot be shown a picture at all is not covered by this: there
	// OCR is the only path rather than a downgrade, and it runs regardless.
	AllowFallback bool `json:"allow_fallback,omitempty"`
}

func (c OCRConfig) NormalizedProvider() OCRProvider {
	if c.Provider == "" {
		return OCRProviderTencentCloud
	}
	return c.Provider
}

func (c OCRConfig) NormalizedRegion() string {
	region := strings.TrimSpace(c.Region)
	if region == "" {
		return "ap-guangzhou"
	}
	return region
}

func (c OCRConfig) Validate() error {
	switch c.NormalizedProvider() {
	case OCRProviderTencentCloud:
		if strings.TrimSpace(c.SecretID) == "" {
			return fmt.Errorf("%w：请填写 SecretId", ErrInvalidOCRConfig)
		}
		if strings.TrimSpace(c.SecretKey) == "" {
			return fmt.Errorf("%w：请填写 SecretKey", ErrInvalidOCRConfig)
		}
	default:
		return fmt.Errorf("%w：不支持的服务商 %q", ErrInvalidOCRConfig, c.Provider)
	}
	return nil
}

type ImportedHoldingDraft struct {
	Name          string  `json:"name"`
	Amount        float64 `json:"amount"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
	RawText       string  `json:"raw_text,omitempty"`
}

type FundMatchCandidate struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

type ImportedHoldingPreview struct {
	Name            string               `json:"name"`
	Amount          float64              `json:"amount"`
	YesterdayGain   float64              `json:"yesterday_gain,omitempty"`
	HoldingGain     float64              `json:"holding_gain,omitempty"`
	RecommendedCode string               `json:"recommended_code,omitempty"`
	MatchConfidence float64              `json:"match_confidence,omitempty"`
	Candidates      []FundMatchCandidate `json:"candidates"`
	Warnings        []string             `json:"warnings"`
}

// Which recognition path produced a preview.
const (
	ImportEngineVision = "vision"
	ImportEngineOCR    = "tencent_cloud"
	ImportEngineText   = "text"
)

type PortfolioImportPreview struct {
	ID            string                   `json:"id"`
	Items         []ImportedHoldingPreview `json:"items"`
	Warnings      []string                 `json:"warnings"`
	Engine        string                   `json:"engine"`
	OCRProvider   string                   `json:"ocr_provider"`
	DeclaredTotal float64                  `json:"declared_total,omitempty"`
	ItemsTotal    float64                  `json:"items_total"`
	TotalDiff     float64                  `json:"total_diff,omitempty"`
	GeneratedAt   time.Time                `json:"generated_at"`
}
