package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// IndexHistoryProvider reads daily index closes, used to draw a benchmark next
// to a portfolio's own return curve.
type IndexHistoryProvider struct {
	client  *resty.Client
	baseURL string
}

type IndexHistoryArgs struct {
	Timeout time.Duration
}

func NewIndexHistoryProvider(args IndexHistoryArgs) IndexHistoryProvider {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	return IndexHistoryProvider{client: client, baseURL: "https://quotes.sina.cn"}
}

// shanghai is the exchange calendar the daily bars are labelled in. Falls back to
// a fixed +08:00 offset when the host has no tzdata.
func shanghai() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*60*60)
}

const (
	minIndexBars = 30
	maxIndexBars = 1200
)

type sinaKLineBar struct {
	Day   string `json:"day"`
	Close string `json:"close"`
}

// DailyCloses returns the last `bars` daily closes of an index, oldest first.
// Bars without a usable date or a positive close are dropped rather than
// returned as zeros — a 0 would read as the index crashing to nothing.
func (p IndexHistoryProvider) DailyCloses(ctx context.Context, symbol string, bars int) ([]domain.IndexClose, error) {
	if bars < minIndexBars {
		bars = minIndexBars
	}
	if bars > maxIndexBars {
		bars = maxIndexBars
	}

	resp, err := p.client.R().
		SetContext(ctx).
		SetQueryParams(map[string]string{
			"symbol":  symbol,
			"scale":   "240",
			"ma":      "no",
			"datalen": strconv.Itoa(bars),
		}).
		Get(p.baseURL + "/cn/api/json_v2.php/CN_MarketDataService.getKLineData")
	if err != nil {
		return nil, fmt.Errorf("获取指数历史行情失败: %w", err)
	}
	if resp.IsError() {
		return nil, fmt.Errorf("获取指数历史行情失败：上游返回 %d", resp.StatusCode())
	}

	var raw []sinaKLineBar
	if err := json.Unmarshal(resp.Body(), &raw); err != nil {
		return nil, fmt.Errorf("指数历史行情格式无法解析: %w", err)
	}

	loc := shanghai()
	out := make([]domain.IndexClose, 0, len(raw))
	for _, bar := range raw {
		date, err := time.ParseInLocation("2006-01-02", bar.Day, loc)
		if err != nil {
			continue
		}
		close, err := strconv.ParseFloat(bar.Close, 64)
		if err != nil || close <= 0 {
			continue
		}
		out = append(out, domain.IndexClose{Date: date, Close: close})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("指数 %s 没有可用的历史行情", symbol)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}
