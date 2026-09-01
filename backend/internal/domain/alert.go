package domain

import (
	"errors"
	"fmt"
	"math"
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
	// MetricIndustryTopWeightPct is the largest single industry's share of the
	// book, seen through its funds. It watches the one risk the holdings table
	// cannot show: a book of five different funds that all bought the same sector.
	MetricIndustryTopWeightPct AlertMetric = "industry_top_weight_pct"
)

func (m AlertMetric) Valid() bool {
	switch m {
	case MetricHoldingPriceAbs, MetricHoldingPricePct, MetricPortfolioPricePct,
		MetricPortfolioDrawdownPct, MetricHoldingGainPct, MetricPortfolioGainPct,
		MetricIndustryTopWeightPct:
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
	ID          string `json:"id"`
	PortfolioID string `json:"portfolio_id"`
	// PortfolioArchived is derived at read time, never stored: an archived book
	// leaves the background sweep, so a rule on it cannot fire however enabled it
	// says it is. Kept separate from Enabled so un-archiving restores exactly what
	// the user had, including a rule they had switched off themselves.
	PortfolioArchived bool          `json:"portfolio_archived,omitempty"`
	Name              string        `json:"name"`
	Metric            AlertMetric   `json:"metric"`
	Comparator        Comparator    `json:"comparator"`
	Threshold         float64       `json:"threshold"`
	Code              string        `json:"code"`
	Severity          AlertSeverity `json:"severity"`
	Channels          []string      `json:"channels"`
	CooldownMinutes   int           `json:"cooldown_minutes"`
	// QuietFrom/QuietTo bound a "HH:MM" window, in market time, during which the
	// rule still records its event but sends nothing outward — so a rule that
	// trips at 03:00 is waiting on the alerts page in the morning instead of
	// arriving as an email in the night. Both empty means no quiet window.
	QuietFrom string `json:"quiet_from,omitempty"`
	QuietTo   string `json:"quiet_to,omitempty"`
	Enabled   bool   `json:"enabled"`
	// RecentFiredCount is how many events this rule produced in the last
	// AlertFiredWindowDays. Derived at read time, never stored.
	//
	// A real 0 is the signal for "this threshold may never be reachable", which is
	// why FiredCountUnknown exists: a count that could not be read must not be
	// published as a rule that has never gone off.
	RecentFiredCount  int  `json:"recent_fired_count,omitempty"`
	FiredCountUnknown bool `json:"fired_count_unknown,omitempty"`
	// FiredWindowDays is the window RecentFiredCount actually covers: the standard
	// window, or the rule's own age when it is younger. A rule two days old cannot
	// have fired last month, so "近 30 天没有触发过" would be a claim about a window
	// that did not exist.
	//
	// Computed on the server rather than in the browser because it needs a clock,
	// and reading one during render is an impure call that re-runs on every
	// re-render and can disagree with itself.
	FiredWindowDays int        `json:"fired_window_days,omitempty"`
	LastTriggeredAt *time.Time `json:"last_triggered_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// AlertEvent is a record of a rule firing.
type AlertEvent struct {
	ID     string `json:"id"`
	RuleID string `json:"rule_id"`
	// RuleName is the name the rule had when this fired, captured at the time.
	//
	// Not a join: the rule may since have been deleted or renamed, and a record of
	// a past firing should say what the thing was called when it happened. Empty
	// for events that predate the column and whose rule was already gone.
	RuleName      string        `json:"rule_name,omitempty"`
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
	// The metrics range from a price to a percentage, so there is no bound worth
	// placing on a threshold — only the requirement that it be a number. A NaN
	// compares false against every observation, so the rule would sit in the list
	// reading as enabled and never fire, with nothing on screen to explain why.
	if math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) {
		return fmt.Errorf("%w：阈值不是一个有效的数字", ErrInvalidAlert)
	}
	if r.Metric.RequiresCode() && strings.TrimSpace(r.Code) == "" {
		return fmt.Errorf("%w：指标 %q 需要填写标的代码", ErrInvalidAlert, r.Metric)
	}
	if r.Severity != "" && !r.Severity.Valid() {
		return fmt.Errorf("%w：未知严重级别 %q", ErrInvalidAlert, r.Severity)
	}
	if err := validateQuietWindow(r.QuietFrom, r.QuietTo); err != nil {
		return err
	}
	return nil
}

func validateQuietWindow(from, to string) error {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" && to == "" {
		return nil
	}
	if from == "" || to == "" {
		return fmt.Errorf("%w：免打扰时段需要同时填写开始和结束时间", ErrInvalidAlert)
	}
	start, okStart := parseClock(from)
	end, okEnd := parseClock(to)
	if !okStart || !okEnd {
		return fmt.Errorf("%w：免打扰时段请填 HH:MM，如 22:00", ErrInvalidAlert)
	}
	if start == end {
		return fmt.Errorf("%w：免打扰时段的开始和结束时间不能相同", ErrInvalidAlert)
	}
	return nil
}

// parseClock turns "22:00" into minutes since midnight.
func parseClock(value string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 || len(parts[0]) == 0 || len(parts[1]) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

// marketZone is the clock a quiet window is read in: the exchange's, not the
// server's. A container running in UTC must still go quiet at the user's 22:00.
func marketZone() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*60*60)
}

// InQuietHours reports whether now falls inside the rule's quiet window. A window
// whose end is before its start wraps midnight (22:00–08:00). The start is
// inclusive and the end exclusive, so 08:00–22:00 and 22:00–08:00 tile the day.
func (r AlertRule) InQuietHours(now time.Time) bool {
	if validateQuietWindow(r.QuietFrom, r.QuietTo) != nil {
		return false
	}
	start, ok := parseClock(r.QuietFrom)
	if !ok {
		return false
	}
	end, ok := parseClock(r.QuietTo)
	if !ok {
		return false
	}
	local := now.In(marketZone())
	minute := local.Hour()*60 + local.Minute()
	if start < end {
		return minute >= start && minute < end
	}
	return minute >= start || minute < end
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

// AlertRuleIdentity is what makes two rules the same alert.
//
// What it watches and when it goes off: the book, the code, the metric, the
// comparison and the threshold. Deliberately not the name, severity, channels or
// cooldown — those decide how it tells you, not what it watches, and a second rule
// that differs only in those adds nothing but a second notification for the same
// event. Wanting another channel is an edit to the rule that exists.
func AlertRuleIdentity(r AlertRule) string {
	return fmt.Sprintf("%s|%s|%s|%s|%.6f",
		r.PortfolioID, NormalizeCode(r.Code), r.Metric, r.Comparator, r.Threshold)
}
