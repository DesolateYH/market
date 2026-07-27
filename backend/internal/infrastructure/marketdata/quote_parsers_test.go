package marketdata

import (
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestParseYahooQuote(t *testing.T) {
	body := []byte(`{"chart":{"result":[{"meta":{"symbol":"NVDA","regularMarketPrice":120.5,"currency":"USD","instrumentType":"EQUITY"}}],"error":null}}`)
	q, err := parseYahooQuote(body, "NVDA")
	if err != nil {
		t.Fatalf("parseYahooQuote: %v", err)
	}
	if q.Source != "YahooFinance" || q.Code != "NVDA" || q.Name != "NVDA" {
		t.Fatalf("unexpected identity: %+v", q)
	}
	if q.Price != 120.5 || q.Currency != "USD" || q.Type != "EQUITY" {
		t.Fatalf("unexpected quote body: %+v", q)
	}
}

func TestParseYahooQuoteFallsBackToTheRequestedCode(t *testing.T) {
	body := []byte(`{"chart":{"result":[{"meta":{"regularMarketPrice":9.5,"currency":"HKD"}}]}}`)
	q, err := parseYahooQuote(body, "0700.HK")
	if err != nil {
		t.Fatalf("parseYahooQuote: %v", err)
	}
	if q.Name != "0700.HK" {
		t.Fatalf("expected the requested code as the name, got %q", q.Name)
	}
}

func TestParseYahooQuoteSurfacesUpstreamErrorAndEmptyResult(t *testing.T) {
	_, err := parseYahooQuote([]byte(`{"chart":{"result":[],"error":{"description":"No data found, symbol may be delisted"}}}`), "ZZZZ")
	if err == nil || !strings.Contains(err.Error(), "delisted") {
		t.Fatalf("expected the upstream description, got %v", err)
	}
	if _, err := parseYahooQuote([]byte(`{"chart":{"result":[]}}`), "ZZZZ"); err == nil {
		t.Fatal("expected an error for an empty result set")
	}
	if _, err := parseYahooQuote([]byte(`not json`), "ZZZZ"); err == nil {
		t.Fatal("expected a parse error for a non-JSON body")
	}
}

func TestParseTuShareQuote(t *testing.T) {
	body := []byte(`{"code":0,"msg":"","data":{"items":[["600519.SH","20260724",1680.5,1.23]]}}`)
	q, err := parseTuShareQuote(body)
	if err != nil {
		t.Fatalf("parseTuShareQuote: %v", err)
	}
	if q.Source != "TuShare" || q.Code != "600519.SH" || q.TradeDate != "20260724" {
		t.Fatalf("unexpected identity: %+v", q)
	}
	if q.Close != 1680.5 || q.PctChg != 1.23 {
		t.Fatalf("unexpected numbers: %+v", q)
	}
}

func TestParseTuShareQuoteRejectsErrorsAndShortRows(t *testing.T) {
	_, err := parseTuShareQuote([]byte(`{"code":40001,"msg":"抱歉，您没有访问该接口的权限"}`))
	if err == nil || !strings.Contains(err.Error(), "权限") {
		t.Fatalf("expected the upstream message, got %v", err)
	}
	if _, err := parseTuShareQuote([]byte(`{"code":0,"data":{"items":[]}}`)); err == nil {
		t.Fatal("expected an error when no rows come back")
	}
	// A row missing pct_chg would panic an index-based read.
	if _, err := parseTuShareQuote([]byte(`{"code":0,"data":{"items":[["600519.SH","20260724",1680.5]]}}`)); err == nil {
		t.Fatal("expected an error for a short row")
	}
	if _, err := parseTuShareQuote([]byte(`not json`)); err == nil {
		t.Fatal("expected a parse error for a non-JSON body")
	}
}

func TestParseTuShareQuoteCollapsesNonFiniteNumbers(t *testing.T) {
	// Non-finite values must not reach encoding/json, which refuses to marshal
	// them and would 500 the quote endpoint.
	q, err := parseTuShareQuote([]byte(`{"code":0,"data":{"items":[["600519.SH","20260724","NaN","Infinity"]]}}`))
	if err != nil {
		t.Fatalf("parseTuShareQuote: %v", err)
	}
	if q.Close != 0 || q.PctChg != 0 {
		t.Fatalf("expected non-finite values collapsed to 0, got %+v", q)
	}
}

func TestParseYahooQuoteDoesNotClaimAnUnrecognizedCode(t *testing.T) {
	// The 404 → ErrUnrecognizedCode mapping belongs to the HTTP layer; a parse
	// failure must not masquerade as "code does not exist".
	_, err := parseYahooQuote([]byte(`{"chart":{"result":[]}}`), "ZZZZ")
	if errors.Is(err, domain.ErrUnrecognizedCode) {
		t.Fatalf("parse errors should not be ErrUnrecognizedCode: %v", err)
	}
}

func TestParseYahooQuoteCarriesPreviousCloseAndDisplayName(t *testing.T) {
	// Without the previous close nothing downstream can compute a day change,
	// and the symbol is a poor display name next to Chinese holdings.
	body := []byte(`{"chart":{"result":[{"meta":{
		"symbol":"AAPL","shortName":"Apple Inc.","longName":"Apple Incorporated",
		"regularMarketPrice":333.02,"chartPreviousClose":321.66,"currency":"USD","instrumentType":"EQUITY"}}]}}`)
	q, err := parseYahooQuote(body, "AAPL")
	if err != nil {
		t.Fatalf("parseYahooQuote: %v", err)
	}
	if q.Close != 321.66 {
		t.Fatalf("previous close not carried: %+v", q)
	}
	if q.Name != "Apple Inc." {
		t.Fatalf("expected the short name, got %q", q.Name)
	}
}

func TestParseYahooQuotePrefersPreviousCloseOverTheChartOne(t *testing.T) {
	body := []byte(`{"chart":{"result":[{"meta":{"symbol":"NVDA","regularMarketPrice":10,"previousClose":9,"chartPreviousClose":8}}]}}`)
	q, _ := parseYahooQuote(body, "NVDA")
	if q.Close != 9 {
		t.Fatalf("expected previousClose to win, got %v", q.Close)
	}
}

func TestParseYahooQuoteFallsBackThroughTheNameFields(t *testing.T) {
	longOnly := []byte(`{"chart":{"result":[{"meta":{"symbol":"TSM","longName":"Taiwan Semiconductor","regularMarketPrice":1}}]}}`)
	if q, _ := parseYahooQuote(longOnly, "TSM"); q.Name != "Taiwan Semiconductor" {
		t.Fatalf("expected the long name, got %q", q.Name)
	}
	symbolOnly := []byte(`{"chart":{"result":[{"meta":{"symbol":"TSM","regularMarketPrice":1}}]}}`)
	if q, _ := parseYahooQuote(symbolOnly, "TSM"); q.Name != "TSM" {
		t.Fatalf("expected the symbol, got %q", q.Name)
	}
}
