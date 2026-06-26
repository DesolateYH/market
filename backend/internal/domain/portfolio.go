package domain

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

var (
	ErrInvalidHolding  = errors.New("invalid holding")
	ErrInvalidAIConfig = errors.New("invalid ai config")
)

type Holding struct {
	Code          string  `json:"code"`
	Name          string  `json:"name,omitempty"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}

func NewHolding(code string, amount float64) (Holding, error) {
	return NormalizeHolding(Holding{Code: code, Amount: amount})
}

func NormalizeHolding(holding Holding) (Holding, error) {
	normalizedCode := NormalizeCode(holding.Code)
	if normalizedCode == "" {
		return Holding{}, fmt.Errorf("%w: code is required", ErrInvalidHolding)
	}
	if holding.Amount <= 0 || !isFiniteAmount(holding.Amount) {
		return Holding{}, fmt.Errorf("%w: amount must be greater than 0", ErrInvalidHolding)
	}
	if holding.CostAmount < 0 || !isFiniteAmount(holding.CostAmount) {
		return Holding{}, fmt.Errorf("%w: cost_amount must be non-negative", ErrInvalidHolding)
	}
	if !isFiniteAmount(holding.YesterdayGain) {
		return Holding{}, fmt.Errorf("%w: yesterday_gain must be finite", ErrInvalidHolding)
	}
	if !isFiniteAmount(holding.HoldingGain) {
		return Holding{}, fmt.Errorf("%w: holding_gain must be finite", ErrInvalidHolding)
	}
	holding.Name = strings.TrimSpace(holding.Name)
	holding.Code = normalizedCode
	return holding, nil
}

func isFiniteAmount(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func NormalizeTuShareCode(code string) string {
	normalizedCode := NormalizeCode(code)
	return strings.Replace(normalizedCode, ".SS", ".SH", 1)
}

type AIProvider string

const (
	AIProviderOpenAICompatible AIProvider = "openai_compatible"
	AIProviderACP              AIProvider = "acp"
)

type AIACPAgent string

const (
	AIACPAgentCustom     AIACPAgent = "custom"
	AIACPAgentCodex      AIACPAgent = "codex_cli"
	AIACPAgentClaudeCode AIACPAgent = "claude_code_cli"
)

type ACPConfig struct {
	Agent          AIACPAgent `json:"agent"`
	Command        string     `json:"command"`
	Args           []string   `json:"args"`
	Cwd            string     `json:"cwd"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	AutoApprove    bool       `json:"auto_approve"`
	Model          string     `json:"model"`         // 选中的 model value id，空 = agent 默认
	ThoughtLevel   string     `json:"thought_level"` // 选中的 thought_level value id，空 = agent 默认
}

// ACPProbedOption 是探测 ACP agent 时发现的一个 select 型会话配置项。
type ACPProbedOption struct {
	ID           string           `json:"id"`
	Category     string           `json:"category"` // "model" | "thought_level" | "mode" | ""
	Name         string           `json:"name"`
	CurrentValue string           `json:"current_value"`
	Values       []ACPProbedValue `json:"values"`
}

type ACPProbedValue struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c ACPConfig) CommandLine() (string, []string) {
	switch c.Agent {
	case AIACPAgentCodex:
		return "npx", []string{"-y", "@zed-industries/codex-acp@0.16.0"}
	case AIACPAgentClaudeCode:
		return "npx", []string{"-y", "@zed-industries/claude-code-acp@0.16.2"}
	default:
		return strings.TrimSpace(c.Command), append([]string(nil), c.Args...)
	}
}

func (c ACPConfig) Timeout() time.Duration {
	if c.TimeoutSeconds <= 0 {
		return 120 * time.Second
	}
	return time.Duration(c.TimeoutSeconds) * time.Second
}

type AIConfig struct {
	Provider     AIProvider `json:"provider"`
	BaseURL      string     `json:"base_url"`
	APIKey       string     `json:"api_key"`
	ModelName    string     `json:"model_name"`
	TushareToken string     `json:"tushare_token"`
	ACPConfig    ACPConfig  `json:"acp_config"`
}

func (c AIConfig) NormalizedProvider() AIProvider {
	if c.Provider == "" {
		return AIProviderOpenAICompatible
	}
	return c.Provider
}

// ModelLabel 返回当前生效模型的人类可读短名，供只读展示（侧边栏徽章）。
func (c AIConfig) ModelLabel() string {
	switch c.NormalizedProvider() {
	case AIProviderACP:
		switch c.ACPConfig.Agent {
		case AIACPAgentClaudeCode:
			switch c.ACPConfig.Model {
			case "", "default":
				return "Opus 4.8（默认）"
			case "sonnet":
				return "Sonnet 4.6"
			case "haiku":
				return "Haiku 4.5"
			default:
				return c.ACPConfig.Model
			}
		case AIACPAgentCodex:
			if m := strings.TrimSpace(c.ACPConfig.Model); m != "" {
				return m
			}
			return "Codex"
		default:
			return "自定义 ACP"
		}
	default:
		if m := strings.TrimSpace(c.ModelName); m != "" {
			return m
		}
		return "未配置"
	}
}

func (c AIConfig) Validate() error {
	switch c.NormalizedProvider() {
	case AIProviderOpenAICompatible:
		if strings.TrimSpace(c.APIKey) == "" {
			return fmt.Errorf("%w: api_key is required", ErrInvalidAIConfig)
		}
		if strings.TrimSpace(c.BaseURL) == "" {
			return fmt.Errorf("%w: base_url is required", ErrInvalidAIConfig)
		}
	case AIProviderACP:
		command, _ := c.ACPConfig.CommandLine()
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("%w: acp command is required", ErrInvalidAIConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported provider %q", ErrInvalidAIConfig, c.Provider)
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
