package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidHolding  = errors.New("invalid holding")
	ErrInvalidAIConfig = errors.New("invalid ai config")
)

type Holding struct {
	Code   string  `json:"code"`
	Amount float64 `json:"amount"`
}

func NewHolding(code string, amount float64) (Holding, error) {
	normalizedCode := NormalizeCode(code)
	if normalizedCode == "" {
		return Holding{}, fmt.Errorf("%w: code is required", ErrInvalidHolding)
	}
	if amount <= 0 {
		return Holding{}, fmt.Errorf("%w: amount must be greater than 0", ErrInvalidHolding)
	}

	return Holding{
		Code:   normalizedCode,
		Amount: amount,
	}, nil
}

func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func NormalizeTuShareCode(code string) string {
	normalizedCode := NormalizeCode(code)
	return strings.Replace(normalizedCode, ".SS", ".SH", 1)
}

type AIConfig struct {
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
	ModelName    string `json:"model_name"`
	TushareToken string `json:"tushare_token"`
}

func (c AIConfig) Validate() error {
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("%w: api_key is required", ErrInvalidAIConfig)
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		return fmt.Errorf("%w: base_url is required", ErrInvalidAIConfig)
	}
	return nil
}

type AssetQuote struct {
	Source         string  `json:"source"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	NetValue       string  `json:"net_value,omitempty"`
	EstimateValue  string  `json:"estimate_value,omitempty"`
	EstimateGrowth string  `json:"estimate_growth,omitempty"`
	Date           string  `json:"date,omitempty"`
	Price          float64 `json:"price,omitempty"`
	Currency       string  `json:"currency,omitempty"`
	Type           string  `json:"type,omitempty"`
	Summary        string  `json:"summary,omitempty"`
	Close          float64 `json:"close,omitempty"`
	TradeDate      string  `json:"trade_date,omitempty"`
	PctChg         float64 `json:"pct_chg,omitempty"`
	Error          string  `json:"error,omitempty"`
}

type AnalyzedHolding struct {
	Code       string     `json:"code"`
	Amount     float64    `json:"amount"`
	Allocation float64    `json:"allocation"`
	Quote      AssetQuote `json:"quote"`
}

type PortfolioSummary struct {
	TotalAmount   float64 `json:"total_amount"`
	HoldingsCount int     `json:"holdings_count"`
}

type PortfolioAnalysis struct {
	Report        string            `json:"report"`
	Summary       PortfolioSummary  `json:"summary"`
	Holdings      []AnalyzedHolding `json:"holdings"`
	Warnings      []string          `json:"warnings"`
	DataSources   []string          `json:"data_sources"`
	SourceResults []SourceResult    `json:"source_results"`
	GeneratedAt   time.Time         `json:"generated_at"`
}
