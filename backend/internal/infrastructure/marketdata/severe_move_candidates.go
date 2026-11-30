package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// severeMoveCandidateLimit is how many names the board prices. The +100% line
// needs a stock to have roughly doubled against the index in ten sessions, and
// on 2026-11-30 the 10th name by ten-day gain was already under +51%.
const severeMoveCandidateLimit = 30

// SevereMoveCandidateProvider lists the 深市主板 stocks with the largest ten-day
// gain, from EastMoney's delayed board. It only picks who gets priced: the
// deviation itself is computed from daily bars, not from this board's f160.
type SevereMoveCandidateProvider struct {
	client  *resty.Client
	baseURL string
}

func NewSevereMoveCandidateProvider(timeout time.Duration) SevereMoveCandidateProvider {
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	return SevereMoveCandidateProvider{client: client, baseURL: "http://push2delay.eastmoney.com"}
}

// SevereMoveCandidates returns the top names by ten-day gain (f160), highest first.
// fs=m:0+t:6 is 深市主板; the '+' must stay literal, so the URL is built by hand.
func (p SevereMoveCandidateProvider) SevereMoveCandidates(ctx context.Context) ([]domain.SevereMoveCandidate, error) {
	url := p.baseURL + "/api/qt/clist/get?fid=f160&po=1&pz=" + strconv.Itoa(severeMoveCandidateLimit) +
		"&pn=1&np=1&fltt=2&invt=2&fs=m:0+t:6&fields=f12,f14"
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		SetHeader("Referer", "https://data.eastmoney.com/").
		Get(url)
	if err != nil {
		return nil, fmt.Errorf("获取十日涨幅榜失败: %w", err)
	}
	if resp.IsError() {
		return nil, fmt.Errorf("获取十日涨幅榜失败：上游返回 %d", resp.StatusCode())
	}
	return parseSevereMoveCandidates(resp.Body())
}

func parseSevereMoveCandidates(body []byte) ([]domain.SevereMoveCandidate, error) {
	var payload struct {
		Data *struct {
			Diff []struct {
				Code string `json:"f12"`
				Name string `json:"f14"`
			} `json:"diff"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("十日涨幅榜无法解析: %w", err)
	}
	if payload.Data == nil || len(payload.Data.Diff) == 0 {
		return nil, fmt.Errorf("上游未返回十日涨幅榜")
	}
	out := make([]domain.SevereMoveCandidate, 0, len(payload.Data.Diff))
	for _, row := range payload.Data.Diff {
		// The code goes into the daily-bar URL, so only a plain 6-digit code passes.
		if len(row.Code) != 6 || !isAllDigits(row.Code) {
			continue
		}
		out = append(out, domain.SevereMoveCandidate{Code: row.Code, Name: row.Name})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("上游未返回十日涨幅榜")
	}
	return out, nil
}
