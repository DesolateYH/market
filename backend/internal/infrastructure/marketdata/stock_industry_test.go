package marketdata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func stubStockIndustry(t *testing.T, h http.HandlerFunc) StockIndustryProvider {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := NewStockIndustryProvider(StockIndustryArgs{})
	p.baseURL = srv.URL
	return p
}

func TestStockIndustryReadsTheIndustryBoard(t *testing.T) {
	p := stubStockIndustry(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":0,"data":{"f57":"600519","f58":"贵州茅台","f127":"白酒Ⅱ","f128":"贵州板块"}}`))
	})

	got, err := p.StockIndustry(context.Background(), "600519")
	if err != nil {
		t.Fatalf("StockIndustry: %v", err)
	}
	if got.Industry != "白酒Ⅱ" || got.Name != "贵州茅台" || got.Code != "600519" {
		t.Fatalf("got %+v", got)
	}
}

// The exchange prefix is not decoration: 000858 under "1." answers with an
// index called 500信息 — a different instrument, HTTP 200, empty industry. A
// wrong guess silently misfiles a holding rather than failing.
func TestStockIndustryPicksTheExchangeFromTheCode(t *testing.T) {
	cases := map[string]string{
		"600519": "1.600519", // 沪市主板
		"688111": "1.688111", // 科创板
		"510300": "1.510300", // 沪市 ETF
		"000858": "0.000858", // 深市主板
		"300750": "0.300750", // 创业板
		"159915": "0.159915", // 深市 ETF
	}
	for code, want := range cases {
		var seen string
		p := stubStockIndustry(t, func(w http.ResponseWriter, r *http.Request) {
			seen = r.URL.Query().Get("secid")
			_, _ = w.Write([]byte(`{"rc":0,"data":{"f57":"` + code + `","f58":"x","f127":"银行Ⅱ"}}`))
		})
		if _, err := p.StockIndustry(context.Background(), code); err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		if seen != want {
			t.Fatalf("%s asked for secid %q, want %q", code, seen, want)
		}
	}
}

// An index ETF belongs to no industry, and the upstream says so with an empty
// field rather than an error. Reporting it as an industry named "" would put a
// blank slice in the mix; it has to read as "not classified".
func TestStockIndustryTreatsAnEmptyBoardAsUnclassified(t *testing.T) {
	p := stubStockIndustry(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":0,"data":{"f57":"510300","f58":"沪深300ETF华泰柏瑞","f127":"","f128":""}}`))
	})

	_, err := p.StockIndustry(context.Background(), "510300")
	if !errors.Is(err, domain.ErrUnclassifiedCode) {
		t.Fatalf("err = %v, want ErrUnclassifiedCode", err)
	}
}

// An OTC fund code is not on this board at all; the upstream answers 200 with a
// null payload, which must not decode into a zero-valued industry.
func TestStockIndustryRejectsACodeTheBoardDoesNotCarry(t *testing.T) {
	p := stubStockIndustry(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":100,"data":null}`))
	})

	_, err := p.StockIndustry(context.Background(), "005827")
	if err == nil {
		t.Fatal("expected an error for a code the board does not carry")
	}
	if !strings.Contains(err.Error(), "005827") {
		t.Fatalf("the error should name the code, got %v", err)
	}
}

// Anything that is not a six-digit A-share code never reaches the network: a
// Yahoo ticker would come back as some unrelated Chinese instrument.
func TestStockIndustryDoesNotAskAboutForeignTickers(t *testing.T) {
	asked := false
	p := stubStockIndustry(t, func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		_, _ = w.Write([]byte(`{"rc":0,"data":{"f57":"x","f127":"银行Ⅱ"}}`))
	})

	// Unclassified, not unrecognized: a fund's top ten holds HK and US names, and
	// they are valid holdings this board does not cover. The distinction is what
	// stops the cache from re-asking about 腾讯控股 on every render.
	_, err := p.StockIndustry(context.Background(), "AAPL")
	if !errors.Is(err, domain.ErrUnclassifiedCode) {
		t.Fatalf("err = %v, want ErrUnclassifiedCode", err)
	}
	if asked {
		t.Fatal("a foreign ticker must not be sent to the A-share board")
	}
}
