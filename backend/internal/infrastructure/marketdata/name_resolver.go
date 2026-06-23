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

// ResolveName returns the Chinese name for code, or "" when nothing matches.
// Network/parse failures are returned as errors so callers can decide; a blank
// code returns ("", nil).
func (r NameResolver) ResolveName(ctx context.Context, code string) (string, error) {
	query := strings.TrimSpace(code)
	if query == "" {
		return "", nil
	}
	endpoint := fmt.Sprintf("%s?input=%s&type=14&token=%s&count=5",
		r.baseURL, url.QueryEscape(query), eastMoneySuggestToken)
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
	if len(data.QuotationCodeTable.Data) == 0 {
		return "", nil
	}
	return strings.TrimSpace(data.QuotationCodeTable.Data[0].Name), nil
}

type eastMoneySuggestResponse struct {
	QuotationCodeTable struct {
		Data []struct {
			Code string `json:"Code"`
			Name string `json:"Name"`
		} `json:"Data"`
	} `json:"QuotationCodeTable"`
}
