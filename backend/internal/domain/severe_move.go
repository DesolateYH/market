package domain

import "time"

// 严重异常波动（深交所《交易规则》5.4.4 条）里能按公开规则复算的那一条：连续十个
// 交易日内日收盘价涨跌幅偏离值累计达到 +100%。5.4.3 条给的算法是
//
//	累计值 =（期末收盘价/期初前收盘价-1）-（对应指数期末收盘点数/期初前收盘点数-1）
//
// 规则原文没写「对应指数」是哪一个。用深证A指复算，2026-11 的三次结果（北纬科技
// 11-24、华东重机 11-25 触发，真视通 11-26 未触发）都对得上交易所公告；用深证成指
// 对不上。所以这里只对深市主板成立，沪市、创业板、科创板的阈值和指数没有核对过。
const (
	SevereMoveWindowDays  = 10
	SevereMoveIndexSymbol = "sz399107"
	SevereMoveIndexName   = "深证A指"
)

// severeMoveThreshold 是累计偏离值的触发线（+100%）。
const severeMoveThreshold = 1.0

// SevereMove 是一只票在它最后一根日线那天的累计偏离值和临界价。
type SevereMove struct {
	Date  string  `json:"date"`
	Close float64 `json:"close"`
	// DeviationPct 是累计偏离值，取十个交易日内各个起点里最大的那个。
	DeviationPct float64 `json:"deviation_pct"`
	// WindowDays 是取到最大值的那一段有几个交易日。
	WindowDays int `json:"window_days"`
	// CriticalPrice 是临界价：这一天收盘达到它就触发。它跟着当天指数走，盘中会变。
	CriticalPrice float64 `json:"critical_price"`
	// HeadroomPct 是现价离临界价还有几个点；零或负数就是已经触发。
	HeadroomPct float64 `json:"headroom_pct"`
	Triggered   bool    `json:"triggered"`
	// ResetAfter 是窗口里上一次触发的日期，之后的累计值从它的下一个交易日重新起算。
	// 这是按日线推出来的，不是读的交易所公告。
	ResetAfter string `json:"reset_after,omitempty"`
	// NextCriticalFlat 是下一个交易日、假设指数平盘时的临界价。
	NextCriticalFlat float64 `json:"next_critical_flat"`
	NextHeadroomPct  float64 `json:"next_headroom_pct"`
}

type severeMoveBar struct {
	date  time.Time
	stock float64
	index float64
}

// ComputeSevereMove 算一只票最后一根日线那天的累计偏离值和临界价。stock 和 index
// 都按日期升序；只用两边都有的交易日（停牌的日子不占窗口）。不足两根时返回 false。
func ComputeSevereMove(stock, index []IndexClose) (SevereMove, bool) {
	indexByDay := make(map[string]float64, len(index))
	for _, bar := range index {
		indexByDay[bar.Date.Format("2006-01-02")] = bar.Close
	}
	bars := make([]severeMoveBar, 0, len(stock))
	for _, bar := range stock {
		level, ok := indexByDay[bar.Date.Format("2006-01-02")]
		if !ok || bar.Close <= 0 || level <= 0 {
			continue
		}
		bars = append(bars, severeMoveBar{date: bar.Date, stock: bar.Close, index: level})
	}
	if len(bars) < 2 {
		return SevereMove{}, false
	}

	// 从头走一遍，记下最近一次触发在哪一天：之后的窗口不能再往它前面取起点。
	reset := -1
	last := len(bars) - 1
	for t := 1; t < last; t++ {
		if deviation, _ := severeDeviation(bars, t, reset); deviation >= severeMoveThreshold {
			reset = t
		}
	}

	deviation, base := severeDeviation(bars, last, reset)
	today := bars[last]
	critical := severeCritical(bars, last, reset, today.index)
	out := SevereMove{
		Date:          today.date.Format("2006-01-02"),
		Close:         today.stock,
		DeviationPct:  deviation * 100,
		WindowDays:    last - base,
		CriticalPrice: critical,
		HeadroomPct:   (critical/today.stock - 1) * 100,
		Triggered:     deviation >= severeMoveThreshold,
	}
	if reset >= 0 && last-reset <= SevereMoveWindowDays {
		out.ResetAfter = bars[reset].date.Format("2006-01-02")
	}

	// 下一个交易日：今天也成了可选的起点；今天触发了的话，就只剩今天这一个起点。
	nextReset := reset
	if out.Triggered {
		nextReset = last
	}
	next := append(bars[:last+1:last+1], severeMoveBar{stock: today.stock, index: today.index})
	out.NextCriticalFlat = severeCritical(next, last+1, nextReset, today.index)
	out.NextHeadroomPct = (out.NextCriticalFlat/today.stock - 1) * 100
	return out, true
}

// severeBases 是第 t 天可以取的起点范围 [lo, t-1]：最多往前十个交易日，且不早于上一次触发。
func severeBases(t, reset int) int {
	lo := t - SevereMoveWindowDays
	if lo < 0 {
		lo = 0
	}
	if reset > lo {
		lo = reset
	}
	return lo
}

func severeDeviation(bars []severeMoveBar, t, reset int) (float64, int) {
	best, bestBase := 0.0, t-1
	for b := severeBases(t, reset); b < t; b++ {
		deviation := (bars[t].stock/bars[b].stock - 1) - (bars[t].index/bars[b].index - 1)
		if b == severeBases(t, reset) || deviation > best {
			best, bestBase = deviation, b
		}
	}
	return best, bestBase
}

// severeCritical 是第 t 天、指数收在 indexLevel 时的临界价：各个起点算出来的里面最低的那个。
func severeCritical(bars []severeMoveBar, t, reset int, indexLevel float64) float64 {
	critical := 0.0
	for b := severeBases(t, reset); b < t; b++ {
		price := bars[b].stock * (1 + severeMoveThreshold + indexLevel/bars[b].index - 1)
		if critical == 0 || price < critical {
			critical = price
		}
	}
	return critical
}

// SevereMoveCandidate 是要算临界价的一只票。
type SevereMoveCandidate struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// SevereMoveRow 是看板上的一行。
type SevereMoveRow struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// ChangePct 是这一天的涨跌幅。
	ChangePct float64 `json:"change_pct"`
	SevereMove
}

// SevereMoveBoard 是卡异动看板：十日涨幅靠前的深市主板股票，各自离 +100% 还有多远。
type SevereMoveBoard struct {
	// AsOf 是指数最后一根日线的日期；盘中就是今天，数字还会变。
	AsOf           string          `json:"as_of"`
	IndexName      string          `json:"index_name"`
	IndexClose     float64         `json:"index_close"`
	IndexChangePct float64         `json:"index_change_pct"`
	Rows           []SevereMoveRow `json:"rows"`
	// Failed 是日线没取到的票。它们没被算，不等于它们离触发线很远。
	Failed []string `json:"failed"`
	// Suspended 是最后一根日线不在 AsOf 那天的票（停牌）。
	Suspended []string `json:"suspended"`
}
