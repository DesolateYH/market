package domain

// SectorFlow is one sector's same-day main-capital flow reading. MainInflowYi
// is in 亿元 and negative for a net outflow; ChangePct/InflowPct are percents.
type SectorFlow struct {
	Name         string  `json:"name"`
	ChangePct    float64 `json:"change_pct"`
	MainInflowYi float64 `json:"main_inflow_yi"`
	InflowPct    float64 `json:"inflow_pct"`
}

// MarketContext is the market-level evidence pack fed to AI recommendation
// prompts next to the per-fund data: the day's strongest sector inflows and
// outflows, stamped with when they were observed. A recommendation that names
// a "资金面" signal must be able to point back at this block — the AI is told
// not to invent flow data when the block is absent.
type MarketContext struct {
	AsOf        string       `json:"as_of"`
	TopInflows  []SectorFlow `json:"top_inflows"`
	TopOutflows []SectorFlow `json:"top_outflows"`
	Note        string       `json:"note,omitempty"`
}
