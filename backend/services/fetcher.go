package services

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"market-backend/models"
)

type DataFetcher struct {
	TushareToken string
	Client       *resty.Client
}

func NewDataFetcher(tushareToken string) *DataFetcher {
	client := resty.New()
	client.SetTimeout(10 * time.Second)
	return &DataFetcher{
		TushareToken: tushareToken,
		Client:       client,
	}
}

func (f *DataFetcher) FetchEastMoney(code string) models.FundData {
	url := fmt.Sprintf("http://fundgz.1234567.com.cn/js/%s.js", code)
	resp, err := f.Client.R().Get(url)
	if err != nil {
		return models.FundData{Error: fmt.Sprintf("天天基金接口请求失败: %v", err)}
	}

	body := string(resp.Body())
	re := regexp.MustCompile(`jsonpgz\((.*)\)`)
	match := re.FindStringSubmatch(body)
	if len(match) > 1 {
		var data map[string]interface{}
		if err := json.Unmarshal([]byte(match[1]), &data); err == nil {
			return models.FundData{
				Source:         "EastMoney",
				Code:           getString(data, "fundcode"),
				Name:           getString(data, "name"),
				NetValue:       getString(data, "dwjz"),
				EstimateValue:  getString(data, "gsz"),
				EstimateGrowth: getString(data, "gszzl"),
				Date:           getString(data, "jzrq"),
			}
		}
	}
	return models.FundData{Error: "无法解析天天基金数据"}
}

func (f *DataFetcher) FetchYahoo(code string) models.FundData {
	// 简单的 Yahoo Finance API 抓取
	url := fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s?region=US&lang=en-US&includePrePost=false&interval=1d&useYfid=true&range=1d", code)
	resp, err := f.Client.R().
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36").
		Get(url)

	if err != nil {
		return models.FundData{Error: fmt.Sprintf("Yahoo Finance请求失败: %v", err)}
	}

	var data map[string]interface{}
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return models.FundData{Error: "Yahoo解析失败"}
	}

	// 简化的解析逻辑
	chart, ok := data["chart"].(map[string]interface{})
	if !ok {
		return models.FundData{Error: "Yahoo结构异常"}
	}
	resultObj, ok := chart["result"].([]interface{})
	if !ok || len(resultObj) == 0 {
		return models.FundData{Error: "Yahoo未找到数据"}
	}
	
	res := resultObj[0].(map[string]interface{})
	meta, ok := res["meta"].(map[string]interface{})
	if !ok {
		return models.FundData{Error: "Yahoo meta解析异常"}
	}

	price := getFloat(meta, "regularMarketPrice")
	currency := getString(meta, "currency")
	instrumentType := getString(meta, "instrumentType")

	return models.FundData{
		Source:   "YahooFinance",
		Code:     code,
		Name:     code, // Yahoo chart API does not return full name easily without options
		Price:    price,
		Currency: currency,
		Type:     instrumentType,
	}
}

func (f *DataFetcher) FetchTuShare(code string) models.FundData {
	if f.TushareToken == "" {
		return models.FundData{Error: "未配置 TuShare Token"}
	}

	url := "http://api.tushare.pro"
	payload := map[string]interface{}{
		"api_name": "daily",
		"token":    f.TushareToken,
		"params": map[string]string{
			"ts_code": code,
		},
		"fields": "ts_code,trade_date,close,pct_chg",
	}

	resp, err := f.Client.R().
		SetHeader("Content-Type", "application/json").
		SetBody(payload).
		Post(url)

	if err != nil {
		return models.FundData{Error: fmt.Sprintf("TuShare请求失败: %v", err)}
	}

	var data map[string]interface{}
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return models.FundData{Error: "TuShare响应解析失败"}
	}

	codeStatus := getFloat(data, "code")
	if codeStatus != 0 {
		msg := getString(data, "msg")
		return models.FundData{Error: fmt.Sprintf("TuShare API返回错误: %s", msg)}
	}

	d := data["data"].(map[string]interface{})
	items, ok := d["items"].([]interface{})
	if ok && len(items) > 0 {
		firstItem := items[0].([]interface{})
		if len(firstItem) >= 4 {
			return models.FundData{
				Source:    "TuShare",
				Code:      fmt.Sprintf("%v", firstItem[0]),
				TradeDate: fmt.Sprintf("%v", firstItem[1]),
				Close:     firstItem[2].(float64),
				PctChg:    firstItem[3].(float64),
			}
		}
	}

	return models.FundData{Error: "TuShare找不到对应代码的数据"}
}

func (f *DataFetcher) GetFundData(code string) models.FundData {
	code = strings.ToUpper(strings.TrimSpace(code))
	
	// 如果是纯6位数字
	matched, _ := regexp.MatchString(`^\d{6}$`, code)
	if matched {
		return f.FetchEastMoney(code)
	}

	if strings.HasSuffix(code, ".SS") || strings.HasSuffix(code, ".SZ") {
		if f.TushareToken != "" {
			tsCode := strings.Replace(code, ".SS", ".SH", 1)
			return f.FetchTuShare(tsCode)
		}
		return f.FetchYahoo(code)
	}

	return f.FetchYahoo(code)
}

// 辅助解析方法
func getString(m map[string]interface{}, key string) string {
	if val, ok := m[key]; ok && val != nil {
		return fmt.Sprintf("%v", val)
	}
	return ""
}

func getFloat(m map[string]interface{}, key string) float64 {
	if val, ok := m[key]; ok && val != nil {
		if f, ok := val.(float64); ok {
			return f
		}
	}
	return 0
}
