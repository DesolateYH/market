package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const eastMoneySuggestToken = "D43BF722C8E33BDC906FB84D85E326E8"

// NameResolver resolves a security code to its Chinese display name via the
// EastMoney suggest endpoint. It covers funds, A-shares, HK and US stocks.
type NameResolver struct {
	client  *resty.Client
	baseURL string
}

func NewNameResolver(timeout time.Duration) NameResolver {
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	return NameResolver{
		client:  resty.New().SetTimeout(timeout),
		baseURL: "https://searchapi.eastmoney.com/api/suggest/get",
	}
}

// ResolveName returns the Chinese name for code, or "" when nothing matches
// exactly. Suggest is fuzzy, so only candidates whose Code equals the input
// (after stripping the .SS/.SZ market suffix) are accepted; ambiguous codes
// are disambiguated to stay consistent with the quote routing in provider.go
// (bare 6-digit → fund, .SS/.SZ → the exchange's A-share).
// Network/parse failures are returned as errors so callers can decide; a blank
// code returns ("", nil).
func (r NameResolver) ResolveName(ctx context.Context, code string) (string, error) {
	query := strings.ToUpper(strings.TrimSpace(code))
	if query == "" {
		return "", nil
	}
	bare, market := splitMarketSuffix(query)
	endpoint := fmt.Sprintf("%s?input=%s&type=14&token=%s&count=5",
		r.baseURL, url.QueryEscape(bare), eastMoneySuggestToken)
	resp, err := r.client.R().SetContext(ctx).Get(endpoint)
	if err != nil {
		return "", fmt.Errorf("EastMoney suggest failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return "", fmt.Errorf("EastMoney suggest returned status %d", resp.StatusCode())
	}
	var data eastMoneySuggestResponse
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return "", fmt.Errorf("EastMoney suggest parse failed: %w", err)
	}

	var exact []eastMoneySuggestItem
	for _, item := range data.QuotationCodeTable.Data {
		if strings.EqualFold(strings.TrimSpace(item.Code), bare) {
			exact = append(exact, item)
		}
	}
	if len(exact) == 0 {
		return "", nil
	}
	item, ok := pickSuggestItem(exact, bare, market)
	if !ok {
		return "", nil
	}
	return strings.TrimSpace(item.Name), nil
}

// splitMarketSuffix strips the quote-input market suffix: "600519.SS" → ("600519", "SS").
func splitMarketSuffix(code string) (bare, market string) {
	for _, suffix := range []string{".SS", ".SZ"} {
		if strings.HasSuffix(code, suffix) {
			return strings.TrimSuffix(code, suffix), suffix[1:]
		}
	}
	return code, ""
}

// pickSuggestItem disambiguates exact-code candidates. An explicit market
// suffix only accepts that exchange's A-share (QuoteID prefix "1." = SH,
// "0." = SZ); a bare 6-digit code prefers funds to match provider.go routing.
func pickSuggestItem(exact []eastMoneySuggestItem, bare, market string) (eastMoneySuggestItem, bool) {
	switch market {
	case "SS":
		return findAStock(exact, "1.")
	case "SZ":
		return findAStock(exact, "0.")
	}
	if isSixDigits(bare) {
		for _, classify := range []string{"OTCFUND", "Fund"} {
			for _, item := range exact {
				if item.Classify == classify {
					return item, true
				}
			}
		}
	}
	return exact[0], true
}

func findAStock(items []eastMoneySuggestItem, quoteIDPrefix string) (eastMoneySuggestItem, bool) {
	for _, item := range items {
		if item.Classify == "AStock" && strings.HasPrefix(item.QuoteID, quoteIDPrefix) {
			return item, true
		}
	}
	return eastMoneySuggestItem{}, false
}

func isSixDigits(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type eastMoneySuggestItem struct {
	Code     string `json:"Code"`
	Name     string `json:"Name"`
	Classify string `json:"Classify"`
	QuoteID  string `json:"QuoteID"`
}

type eastMoneySuggestResponse struct {
	QuotationCodeTable struct {
		Data []eastMoneySuggestItem `json:"Data"`
	} `json:"QuotationCodeTable"`
}
