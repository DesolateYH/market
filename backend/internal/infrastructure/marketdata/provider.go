package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

type ProviderArgs struct {
	Timeout time.Duration
}

// endpoints are the upstream base URLs. Split out so tests can point them at a
// local server — the fetch paths (404 handling, status errors, which upstream
// a code goes to) are otherwise unreachable without the real internet.
type endpoints struct {
	yahoo      string
	eastMoney  string
	tuShare    string
	fundDetail string
}

func defaultEndpoints() endpoints {
	return endpoints{
		yahoo:      "https://query1.finance.yahoo.com",
		eastMoney:  "https://fundmobapi.eastmoney.com",
		tuShare:    "https://api.tushare.pro",
		fundDetail: "https://fund.eastmoney.com",
	}
}

type Provider struct {
	client    *resty.Client
	endpoints endpoints
}

func NewProvider(args ProviderArgs) Provider {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}

	client := resty.New()
	client.SetTimeout(timeout)

	return Provider{client: client, endpoints: defaultEndpoints()}
}

func (p Provider) Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error) {
	normalizedCode := domain.NormalizeCode(code)
	if normalizedCode == "" {
		return domain.AssetQuote{}, fmt.Errorf("%w: code is required", domain.ErrInvalidHolding)
	}

	if isAllDigits(normalizedCode) {
		// CN funds and A-shares are exactly 6 digits. Any other all-numeric
		// code (e.g. "11111") is neither a valid fund/A-share nor a Yahoo
		// ticker, so reject it with a clear message instead of blindly
		// querying Yahoo and surfacing an opaque 404.
		if len(normalizedCode) == 6 {
			return p.fetchEastMoney(ctx, normalizedCode)
		}
		return domain.AssetQuote{}, fmt.Errorf(
			"%w: %q 不是有效代码（基金/A股应为 6 位数字，如 110011、600519；美股/港股请用字母代码或带 .SS/.SZ 后缀）",
			domain.ErrUnrecognizedCode, normalizedCode)
	}

	if strings.HasSuffix(normalizedCode, ".SS") || strings.HasSuffix(normalizedCode, ".SZ") {
		if strings.TrimSpace(tushareToken) != "" {
			return p.fetchTuShare(ctx, domain.NormalizeTuShareCode(normalizedCode), tushareToken)
		}
		return p.fetchYahoo(ctx, normalizedCode)
	}

	return p.fetchYahoo(ctx, normalizedCode)
}

func isAllDigits(code string) bool {
	if code == "" {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (p Provider) fetchEastMoney(ctx context.Context, code string) (domain.AssetQuote, error) {
	// fundgz.1234567.com.cn/js/<code>.js（jsonpgz 估值接口）自 2026-07 起对任何
	// UA/Referer 都返回 HTTP 200 的“页面未找到”HTML，接口已下线——按大括号截取
	// 会撞上页面 CSS 并报 invalid character 'f'。改用天天基金移动端 API：纯 JSON，
	// 含确认净值 NAV / 日涨幅 NAVCHGRT 与盘中估值 GSZ/GSZZL（非交易时段为 null），
	// 代码不存在或非基金代码时 Datas 为空。
	url := fmt.Sprintf("%s/FundMNewApi/FundMNFInfo?plat=Android&appType=ttjj&product=EFund&Version=1&deviceid=market-backend&Fcodes=%s", p.endpoints.eastMoney, code)
	resp, err := p.client.R().SetContext(ctx).Get(url)
	if err != nil {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney request failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney returned status %d", resp.StatusCode())
	}

	quote, err := parseFundMobQuote(resp.Body(), code)
	if err != nil {
		return domain.AssetQuote{}, err
	}

	// Best-effort enrichment: attach trailing returns, net-value curve, peer
	// ranking, scale, asset allocation and manager so the AI can reason about
	// trend and fundamentals, not just the latest snapshot. A failure here
	// must not drop the base quote.
	if detail, err := p.fetchFundDetail(ctx, code); err == nil {
		quote.Performance = detail.Performance
		quote.Profile = detail.Profile
		if quote.Name == "" && detail.Name != "" {
			quote.Name = detail.Name
		}
	}

	return quote, nil
}

func (p Provider) fetchYahoo(ctx context.Context, code string) (domain.AssetQuote, error) {
	url := fmt.Sprintf("%s/v8/finance/chart/%s?region=US&lang=en-US&includePrePost=false&interval=1d&useYfid=true&range=1d", p.endpoints.yahoo, code)
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		Get(url)
	if err != nil {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance request failed: %w", err)
	}
	if resp.StatusCode() == httpStatusNotFound {
		return domain.AssetQuote{}, fmt.Errorf(
			"%w: Yahoo Finance 未找到标的 %q（请确认代码是否正确）", domain.ErrUnrecognizedCode, code)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance returned status %d", resp.StatusCode())
	}

	return parseYahooQuote(resp.Body(), code)
}

func parseYahooQuote(body []byte, code string) (domain.AssetQuote, error) {
	var data yahooChartResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance response parse failed: %w", err)
	}
	if data.Chart.Error != nil {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance error: %s", data.Chart.Error.Description)
	}
	if len(data.Chart.Result) == 0 {
		return domain.AssetQuote{}, errors.New("Yahoo Finance did not return quote data")
	}

	meta := data.Chart.Result[0].Meta
	// previousClose is what makes a day change computable; Yahoo only fills
	// chartPreviousClose on some responses, so accept either.
	close := meta.PreviousClose
	if close == 0 {
		close = meta.ChartPreviousClose
	}
	return domain.AssetQuote{
		Source:   "YahooFinance",
		Code:     code,
		Name:     firstNonEmpty(meta.ShortName, firstNonEmpty(meta.LongName, firstNonEmpty(meta.Symbol, code))),
		Price:    meta.RegularMarketPrice,
		Close:    finiteOrZero(close),
		Currency: meta.Currency,
		Type:     meta.InstrumentType,
	}, nil
}

func (p Provider) fetchTuShare(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error) {
	payload := tushareRequest{
		APIName: "daily",
		Token:   tushareToken,
		Params: map[string]string{
			"ts_code": code,
		},
		Fields: "ts_code,trade_date,close,pct_chg",
	}

	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("Content-Type", "application/json").
		SetBody(payload).
		Post(p.endpoints.tuShare)
	if err != nil {
		return domain.AssetQuote{}, fmt.Errorf("TuShare request failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return domain.AssetQuote{}, fmt.Errorf("TuShare returned status %d", resp.StatusCode())
	}

	return parseTuShareQuote(resp.Body())
}

func parseTuShareQuote(body []byte) (domain.AssetQuote, error) {
	var data tushareResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return domain.AssetQuote{}, fmt.Errorf("TuShare response parse failed: %w", err)
	}
	if data.Code != 0 {
		return domain.AssetQuote{}, fmt.Errorf("TuShare API returned error: %s", data.Message)
	}
	if len(data.Data.Items) == 0 || len(data.Data.Items[0]) < 4 {
		return domain.AssetQuote{}, errors.New("TuShare did not return quote data")
	}

	firstItem := data.Data.Items[0]
	return domain.AssetQuote{
		Source:    "TuShare",
		Code:      fmt.Sprintf("%v", firstItem[0]),
		TradeDate: fmt.Sprintf("%v", firstItem[1]),
		Close:     numberFromAny(firstItem[2]),
		PctChg:    numberFromAny(firstItem[3]),
	}, nil
}

const (
	httpStatusBadRequest = 400
	httpStatusNotFound   = 404
)

type fundMobResponse struct {
	Datas []struct {
		FCode     string `json:"FCODE"`
		ShortName string `json:"SHORTNAME"`
		PDate     string `json:"PDATE"`
		NAV       string `json:"NAV"`
		AccNAV    string `json:"ACCNAV"`
		NavChgRt  string `json:"NAVCHGRT"`
		GSZ       string `json:"GSZ"`
		GSZZL     string `json:"GSZZL"`
	} `json:"Datas"`
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg"`
}

func parseFundMobQuote(body []byte, code string) (domain.AssetQuote, error) {
	var data fundMobResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney response parse failed: %w", err)
	}
	if !data.Success {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney API error: %s", firstNonEmpty(data.ErrMsg, "unknown"))
	}
	if len(data.Datas) == 0 {
		return domain.AssetQuote{}, fmt.Errorf(
			"%w: EastMoney 未找到基金 %q（代码不存在或不是场外基金；A股请用 .SS/.SZ 后缀）",
			domain.ErrUnrecognizedCode, code)
	}
	d := data.Datas[0]
	if d.FCode == "" {
		return domain.AssetQuote{}, errors.New("EastMoney response does not contain fund code")
	}
	return domain.AssetQuote{
		Source:   "EastMoney",
		Code:     d.FCode,
		Name:     d.ShortName,
		NetValue: d.NAV,
		// ACCNAV is the basis a realized return has to be computed on — it is what
		// Data_ACWorthTrend, and therefore FundNavHistory, reports.
		AccumulatedNetValue: d.AccNAV,
		EstimateValue:       d.GSZ,
		EstimateGrowth:      d.GSZZL,
		Date:                d.PDate,
		PctChg:              numberFromAny(d.NavChgRt),
	}, nil
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Symbol             string  `json:"symbol"`
				ShortName          string  `json:"shortName"`
				LongName           string  `json:"longName"`
				RegularMarketPrice float64 `json:"regularMarketPrice"`
				PreviousClose      float64 `json:"previousClose"`
				ChartPreviousClose float64 `json:"chartPreviousClose"`
				Currency           string  `json:"currency"`
				InstrumentType     string  `json:"instrumentType"`
			} `json:"meta"`
		} `json:"result"`
		Error *struct {
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

type tushareRequest struct {
	APIName string            `json:"api_name"`
	Token   string            `json:"token"`
	Params  map[string]string `json:"params"`
	Fields  string            `json:"fields"`
}

type tushareResponse struct {
	Code    int    `json:"code"`
	Message string `json:"msg"`
	Data    struct {
		Items [][]any `json:"items"`
	} `json:"data"`
}

func firstNonEmpty(value string, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func numberFromAny(value any) float64 {
	switch v := value.(type) {
	case float64:
		return finiteOrZero(v)
	case json.Number:
		if number, err := v.Float64(); err == nil {
			return finiteOrZero(number)
		}
		return 0
	case string:
		if number, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return finiteOrZero(number)
		}
		return 0
	default:
		return 0
	}
}

// finiteOrZero collapses NaN/±Inf to 0. Third-party payloads can carry "NaN"/
// "Infinity" strings or overflowing numbers, and encoding/json refuses to
// marshal non-finite floats — so an unsanitized value would 500 the quote API.
func finiteOrZero(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return n
}
