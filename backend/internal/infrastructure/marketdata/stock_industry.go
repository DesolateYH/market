package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// StockIndustryProvider resolves an A-share code to the industry board EastMoney
// files it under (push2delay: the delayed mirror, same host the sector flow board
// uses — an industry label does not change intraday).
type StockIndustryProvider struct {
	client  *resty.Client
	baseURL string
}

type StockIndustryArgs struct {
	Timeout time.Duration
}

func NewStockIndustryProvider(args StockIndustryArgs) StockIndustryProvider {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	return StockIndustryProvider{client: client, baseURL: "https://push2delay.eastmoney.com"}
}

// StockIndustry answers which industry board the code trades under.
//
// Three outcomes are deliberately distinct: an industry, ErrUnclassifiedCode for
// something listed but filed under none (index ETFs), and an error naming the
// code for something this board does not carry at all (OTC fund codes, foreign
// tickers). Collapsing the middle case into an error would report an ETF as a
// failed lookup, which invites a retry that will never succeed.
func (p StockIndustryProvider) StockIndustry(ctx context.Context, code string) (domain.StockIndustry, error) {
	normalized := domain.NormalizeCode(code)
	secid, ok := domain.ExchangePrefix(normalized)
	if !ok {
		// Unclassified rather than unrecognized: a fund's top ten routinely holds
		// HK and US names, and they are perfectly valid holdings this particular
		// board simply does not cover. Calling them 无法识别的代码 reads as "you
		// typed something wrong", and would also make the cache retry them forever.
		return domain.StockIndustry{}, fmt.Errorf("%w：%s 不在 A 股行业板块里（港股/海外标的暂不归类）",
			domain.ErrUnclassifiedCode, normalized)
	}
	url := p.baseURL + "/api/qt/stock/get?fields=f57,f58,f127&secid=" + secid
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		SetHeader("Referer", "https://quote.eastmoney.com/").
		Get(url)
	if err != nil {
		return domain.StockIndustry{}, fmt.Errorf("获取 %s 所属行业失败: %w", normalized, err)
	}
	if resp.IsError() {
		return domain.StockIndustry{}, fmt.Errorf("获取 %s 所属行业失败：上游返回 %d", normalized, resp.StatusCode())
	}
	var payload stockIndustryResponse
	if err := json.Unmarshal(resp.Body(), &payload); err != nil {
		return domain.StockIndustry{}, fmt.Errorf("%s 的行业数据无法解析: %w", normalized, err)
	}
	// A code the board does not carry answers 200 with a null payload rather than
	// a status; decoded loosely it would become a zero-valued industry.
	if payload.Data == nil {
		return domain.StockIndustry{}, fmt.Errorf("上游没有 %s 这个代码的行业数据", normalized)
	}
	industry := strings.TrimSpace(payload.Data.Industry)
	if industry == "" {
		return domain.StockIndustry{}, fmt.Errorf("%w：%s", domain.ErrUnclassifiedCode, normalized)
	}
	return domain.StockIndustry{
		Code:     normalized,
		Name:     strings.TrimSpace(strings.ReplaceAll(payload.Data.Name, " ", "")),
		Industry: industry,
	}, nil
}

type stockIndustryResponse struct {
	Data *struct {
		Code     string `json:"f57"`
		Name     string `json:"f58"`
		Industry string `json:"f127"`
	} `json:"data"`
}
