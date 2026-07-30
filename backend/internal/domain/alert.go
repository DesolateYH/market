package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidAlert = errors.New("告警规则无效")

type AlertMetric string

const (
	MetricHoldingPriceAbs      AlertMetric = "holding_price_abs"
	MetricHoldingPricePct      AlertMetric = "holding_price_pct"
	MetricPortfolioPricePct    AlertMetric = "portfolio_price_pct"
	MetricPortfolioDrawdownPct AlertMetric = "portfolio_drawdown_pct"
	// MetricHoldingGainPct is a position's return against its own cost — the
	// stop-loss / take-profit rule. The price metrics above only see today's
	// move, which says nothing about whether the position is up or down overall.
	MetricHoldingGainPct AlertMetric = "holding_gain_pct"
	// MetricPortfolioGainPct is the same against the whole book's cost.
	MetricPortfolioGainPct AlertMetric = "portfolio_gain_pct"
)

func (m AlertMetric) Valid() bool {
	switch m {
	case MetricHoldingPriceAbs, MetricHoldingPricePct, MetricPortfolioPricePct,
		MetricPortfolioDrawdownPct, MetricHoldingGainPct, MetricPortfolioGainPct:
		return true
	}
	return false
}

// RequiresCode reports whether the metric targets a single holding (needs a code).
func (m AlertMetric) RequiresCode() bool {
	return m == MetricHoldingPriceAbs || m == MetricHoldingPricePct || m == MetricHoldingGainPct
}

type Comparator string

const (
	ComparatorGT Comparator = "gt"
	ComparatorLT Comparator = "lt"
)

func (c Comparator) Valid() bool { return c == ComparatorGT || c == ComparatorLT }

// Compare reports whether observed satisfies the comparator against threshold.
func (c Comparator) Compare(observed, threshold float64) bool {
	switch c {
	case ComparatorGT:
		return observed > threshold
	case ComparatorLT:
		return observed < threshold
	}
	return false
}

type AlertSeverity string

const (
	SeverityInfo     AlertSeverity = "info"
	SeverityWarning  AlertSeverity = "warning"
	SeverityCritical AlertSeverity = "critical"
)

func (s AlertSeverity) Valid() bool {
	switch s {
	case SeverityInfo, SeverityWarning, SeverityCritical:
		return true
	}
	return false
}

// AlertRule is a price-based condition on a portfolio (or one of its holdings).
type AlertRule struct {
	ID              string        `json:"id"`
	PortfolioID     string        `json:"portfolio_id"`
	Name            string        `json:"name"`
	Metric          AlertMetric   `json:"metric"`
	Comparator      Comparator    `json:"comparator"`
	Threshold       float64       `json:"threshold"`
	Code            string        `json:"code"`
	Severity        AlertSeverity `json:"severity"`
	Channels        []string      `json:"channels"`
	CooldownMinutes int           `json:"cooldown_minutes"`
	Enabled         bool          `json:"enabled"`
	LastTriggeredAt *time.Time    `json:"last_triggered_at,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

// AlertEvent is a record of a rule firing.
type AlertEvent struct {
	ID            string        `json:"id"`
	RuleID        string        `json:"rule_id"`
	PortfolioID   string        `json:"portfolio_id"`
	FiredAt       time.Time     `json:"fired_at"`
	Severity      AlertSeverity `json:"severity"`
	Message       string        `json:"message"`
	ObservedValue float64       `json:"observed_value"`
	Threshold     float64       `json:"threshold"`
}

func ValidateAlertRule(r AlertRule) error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("%w：请填写规则名称", ErrInvalidAlert)
	}
	if err := validateNameLength(r.Name, "规则名称", ErrInvalidAlert); err != nil {
		return err
	}
	if strings.TrimSpace(r.PortfolioID) == "" {
		return fmt.Errorf("%w：请选择组合", ErrInvalidAlert)
	}
	if !r.Metric.Valid() {
		return fmt.Errorf("%w：未知指标 %q", ErrInvalidAlert, r.Metric)
	}
	if !r.Comparator.Valid() {
		return fmt.Errorf("%w：未知比较方式 %q", ErrInvalidAlert, r.Comparator)
	}
	if r.Metric.RequiresCode() && strings.TrimSpace(r.Code) == "" {
		return fmt.Errorf("%w：指标 %q 需要填写标的代码", ErrInvalidAlert, r.Metric)
	}
	if r.Severity != "" && !r.Severity.Valid() {
		return fmt.Errorf("%w：未知严重级别 %q", ErrInvalidAlert, r.Severity)
	}
	return nil
}

// QuotePrice extracts a numeric price from a quote: Price, else Close, else a
// parseable NetValue / EstimateValue string. ok=false if none is usable.
func QuotePrice(q AssetQuote) (float64, bool) {
	if q.Price != 0 {
		return q.Price, true
	}
	if q.Close != 0 {
		return q.Close, true
	}
	for _, s := range []string{q.NetValue, q.EstimateValue} {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && v != 0 {
			return v, true
		}
	}
	return 0, false
}
