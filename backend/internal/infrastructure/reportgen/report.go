package reportgen

import (
	"time"

	"market-backend/internal/domain"
)

// ReportData is the renderer input. It uses only domain + plain types (no
// application import) so reportgen never creates an import cycle.
type ReportData struct {
	GeneratedAt time.Time
	Title       string
	Portfolios  []PortfolioSection
}

type PortfolioSection struct {
	Name                string
	Holdings            []domain.AnalyzedHolding
	AISummaryMD         string
	CumulativeReturnPct float64
	MaxDrawdownPct      float64
	ValuePoints         []ValuePoint
	RecentEvents        []domain.AlertEvent
}

type ValuePoint struct {
	T     time.Time
	Value float64
}

// Renderer writes a report file for the given data + selected sections to outPath.
type Renderer interface {
	Format() string
	Render(data ReportData, sections []string, outPath string) error
}

func hasSection(sections []string, name domain.ReportSection) bool {
	for _, s := range sections {
		if s == string(name) {
			return true
		}
	}
	return false
}
