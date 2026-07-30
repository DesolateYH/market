package domain

import (
	"strings"
	"time"
)

// Benchmark is a market index a portfolio's return can be compared against, so
// "+8%" can be read as beating or trailing the market rather than in isolation.
type Benchmark struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// benchmarks are the indices offered for comparison. Codes are the symbols the
// history provider speaks (Sina: market prefix + index number).
var benchmarks = []Benchmark{
	{Code: "sh000300", Name: "沪深300"},
	{Code: "sh000001", Name: "上证指数"},
	{Code: "sz399001", Name: "深证成指"},
	{Code: "sz399006", Name: "创业板指"},
	{Code: "sh000688", Name: "科创50"},
}

// DefaultBenchmarkCode is the index used where there is nobody to ask — the
// broad-market default for the markets this app tracks.
const DefaultBenchmarkCode = "sh000300"

// Benchmarks lists the selectable indices.
func Benchmarks() []Benchmark {
	out := make([]Benchmark, len(benchmarks))
	copy(out, benchmarks)
	return out
}

// LookupBenchmark resolves a user-supplied code to a known index. Only codes on
// the list are accepted: the code reaches an upstream URL, so it must not be
// free-form input.
func LookupBenchmark(code string) (Benchmark, bool) {
	normalized := strings.ToLower(strings.TrimSpace(code))
	if normalized == "" {
		return Benchmark{}, false
	}
	for _, b := range benchmarks {
		if b.Code == normalized {
			return b, true
		}
	}
	return Benchmark{}, false
}

// IndexClose is one index level at a daily close.
type IndexClose struct {
	Date  time.Time
	Close float64
}
