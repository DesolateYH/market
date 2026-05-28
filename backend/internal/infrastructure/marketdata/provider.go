package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

type ProviderArgs struct {
	Timeout time.Duration
}

type Provider struct {
	client *resty.Client
}

func NewProvider(args ProviderArgs) Provider {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}

	client := resty.New()
	client.SetTimeout(timeout)

	return Provider{client: client}
}

func (p Provider) Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error) {
	normalizedCode := domain.NormalizeCode(code)
	if normalizedCode == "" {
		return domain.AssetQuote{}, fmt.Errorf("%w: code is required", domain.ErrInvalidHolding)
	}

	isChinaFund, _ := regexp.MatchString(`^\d{6}$`, normalizedCode)
	if isChinaFund {
		return p.fetchEastMoney(ctx, normalizedCode)
	}

	if strings.HasSuffix(normalizedCode, ".SS") || strings.HasSuffix(normalizedCode, ".SZ") {
		if strings.TrimSpace(tushareToken) != "" {
			return p.fetchTuShare(ctx, domain.NormalizeTuShareCode(normalizedCode), tushareToken)
		}
		return p.fetchYahoo(ctx, normalizedCode)
	}

	return p.fetchYahoo(ctx, normalizedCode)
}

func (p Provider) fetchEastMoney(ctx context.Context, code string) (domain.AssetQuote, error) {
	url := fmt.Sprintf("http://fundgz.1234567.com.cn/js/%s.js", code)
	resp, err := p.client.R().SetContext(ctx).Get(url)
	if err != nil {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney request failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney returned status %d", resp.StatusCode())
	}

	body := string(resp.Body())
	re := regexp.MustCompile(`jsonpgz\((.*)\)`)
	match := re.FindStringSubmatch(body)
	if len(match) != 2 {
		return domain.AssetQuote{}, errors.New("EastMoney response format is invalid")
	}

	var data eastMoneyResponse
	if err := json.Unmarshal([]byte(match[1]), &data); err != nil {
		return domain.AssetQuote{}, fmt.Errorf("EastMoney response parse failed: %w", err)
	}
	if data.FundCode == "" {
		return domain.AssetQuote{}, errors.New("EastMoney response does not contain fund code")
	}

	return domain.AssetQuote{
		Source:         "EastMoney",
		Code:           data.FundCode,
		Name:           data.Name,
		NetValue:       data.NetValue,
		EstimateValue:  data.EstimateValue,
		EstimateGrowth: data.EstimateGrowth,
		Date:           data.Date,
	}, nil
}

func (p Provider) fetchYahoo(ctx context.Context, code string) (domain.AssetQuote, error) {
	url := fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s?region=US&lang=en-US&includePrePost=false&interval=1d&useYfid=true&range=1d", code)
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		Get(url)
	if err != nil {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance request failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance returned status %d", resp.StatusCode())
	}

	var data yahooChartResponse
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance response parse failed: %w", err)
	}
	if data.Chart.Error != nil {
		return domain.AssetQuote{}, fmt.Errorf("Yahoo Finance error: %s", data.Chart.Error.Description)
	}
	if len(data.Chart.Result) == 0 {
		return domain.AssetQuote{}, errors.New("Yahoo Finance did not return quote data")
	}

	meta := data.Chart.Result[0].Meta
	return domain.AssetQuote{
		Source:   "YahooFinance",
		Code:     code,
		Name:     firstNonEmpty(meta.Symbol, code),
		Price:    meta.RegularMarketPrice,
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
		Post("http://api.tushare.pro")
	if err != nil {
		return domain.AssetQuote{}, fmt.Errorf("TuShare request failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return domain.AssetQuote{}, fmt.Errorf("TuShare returned status %d", resp.StatusCode())
	}

	var data tushareResponse
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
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

const httpStatusBadRequest = 400

type eastMoneyResponse struct {
	FundCode       string `json:"fundcode"`
	Name           string `json:"name"`
	NetValue       string `json:"dwjz"`
	EstimateValue  string `json:"gsz"`
	EstimateGrowth string `json:"gszzl"`
	Date           string `json:"jzrq"`
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Symbol             string  `json:"symbol"`
				RegularMarketPrice float64 `json:"regularMarketPrice"`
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
	number, ok := value.(float64)
	if !ok {
		return 0
	}
	return number
}
