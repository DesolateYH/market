package models

type FundHolding struct {
	Code   string  `json:"code" binding:"required"`
	Amount float64 `json:"amount" binding:"required"`
}

type AIConfig struct {
	BaseURL      string `json:"base_url" binding:"required"`
	APIKey       string `json:"api_key" binding:"required"`
	ModelName    string `json:"model_name"`
	TushareToken string `json:"tushare_token"`
}

type AnalyzeRequest struct {
	Holdings []FundHolding `json:"holdings" binding:"required"`
	AIConfig AIConfig      `json:"ai_config" binding:"required"`
}

type AnalyzeResponse struct {
	MarkdownReport   string                 `json:"markdown_report"`
	PortfolioSummary map[string]interface{} `json:"portfolio_summary"`
}

type FundData struct {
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
