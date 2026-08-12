package domain

// AskContext is the snapshot a portfolio question may be answered from.
// Everything the model is allowed to know is in here — see ai.AskAnswerer.
type AskContext struct {
	PortfolioName string             `json:"portfolio_name"`
	Holdings      []AnalyzedHolding  `json:"holdings"`
	CashAmount    float64            `json:"cash_amount"`
	Summary       PortfolioSummary   `json:"summary"`
	LookThrough   *LookThroughResult `json:"look_through,omitempty"`
	// LatestVerdicts is the most recent structured judgement per holding, so
	// "上次分析怎么说的" is answerable without re-reading the report.
	LatestVerdicts []Verdict `json:"latest_verdicts,omitempty"`
	// RelevantNews carries titles only. Full bodies would crowd out the portfolio
	// data, and a title is enough to answer "有什么相关消息".
	RelevantNews []string `json:"relevant_news,omitempty"`
	// Notes are the caveats that apply to the data above — coverage, staleness,
	// missing quotes. They ride inside the context so the model quotes them.
	Notes []string `json:"notes,omitempty"`
}

// AskTurn is one exchange in the running conversation.
type AskTurn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}
