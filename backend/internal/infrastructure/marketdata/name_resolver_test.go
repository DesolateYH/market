package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
)

func TestNameResolverResolveName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"QuotationCodeTable":{"Data":[{"Code":"600519","Name":"贵州茅台"}],"Status":0}}`))
	}))
	defer srv.Close()

	r := NameResolver{client: resty.New().SetTimeout(2 * time.Second), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), "600519")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "贵州茅台" {
		t.Fatalf("expected 贵州茅台, got %q", name)
	}
}

func TestNameResolverEmptyData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"QuotationCodeTable":{"Data":[],"Status":0}}`))
	}))
	defer srv.Close()

	r := NameResolver{client: resty.New(), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), "ZZZ")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "" {
		t.Fatalf("expected empty name, got %q", name)
	}
}

func TestNameResolverEmptyCode(t *testing.T) {
	r := NewNameResolver(2 * time.Second)
	name, err := r.ResolveName(context.Background(), "   ")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "" {
		t.Fatalf("expected empty name for blank code, got %q", name)
	}
}

// suggest000001 模拟 EastMoney 对 "000001" 的真实响应：同码多资产 + 模糊命中的英股。
const suggest000001 = `{"QuotationCodeTable":{"Data":[
{"Code":"000001","Name":"平安银行","Classify":"AStock","QuoteID":"0.000001"},
{"Code":"000001","Name":"上证指数","Classify":"Index","QuoteID":"1.000001"},
{"Code":"000001","Name":"华夏成长混合","Classify":"OTCFUND","QuoteID":"150.000001"},
{"Code":"0A2O","Name":"LYFT INC","Classify":"LSE","QuoteID":"155.0A2O"}],"Status":0}}`

func newSuggestServer(t *testing.T, body string, gotInput *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotInput != nil {
			*gotInput = r.URL.Query().Get("input")
		}
		_, _ = w.Write([]byte(body))
	}))
}

func resolve(t *testing.T, srv *httptest.Server, code string) string {
	t.Helper()
	r := NameResolver{client: resty.New().SetTimeout(2 * time.Second), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), code)
	if err != nil {
		t.Fatalf("ResolveName(%q): %v", code, err)
	}
	return name
}

// 模糊结果里没有与输入精确相等的代码 → 宁缺毋错，返回空。
func TestNameResolverNoExactMatchReturnsEmpty(t *testing.T) {
	srv := newSuggestServer(t, `{"QuotationCodeTable":{"Data":[{"Code":"600519","Name":"贵州茅台","Classify":"AStock","QuoteID":"1.600519"}],"Status":0}}`, nil)
	defer srv.Close()
	if name := resolve(t, srv, "00519"); name != "" {
		t.Fatalf("expected empty for fuzzy-only match, got %q", name)
	}
}

// 裸 6 位数字与行情路由一致：优先场外基金。
func TestNameResolverBareSixDigitPrefersFund(t *testing.T) {
	srv := newSuggestServer(t, suggest000001, nil)
	defer srv.Close()
	if name := resolve(t, srv, "000001"); name != "华夏成长混合" {
		t.Fatalf("expected 华夏成长混合, got %q", name)
	}
}

// .SZ 后缀：剥离后查询，且只取深市 A 股。
func TestNameResolverSZSuffixPicksShenzhenAStock(t *testing.T) {
	var gotInput string
	srv := newSuggestServer(t, suggest000001, &gotInput)
	defer srv.Close()
	if name := resolve(t, srv, "000001.SZ"); name != "平安银行" {
		t.Fatalf("expected 平安银行, got %q", name)
	}
	if gotInput != "000001" {
		t.Fatalf("expected suffix stripped in query, got input=%q", gotInput)
	}
}

// .SS 后缀但没有沪市 A 股精确命中（000001 沪市那条是指数）→ 返回空。
func TestNameResolverSSSuffixNoAStockReturnsEmpty(t *testing.T) {
	srv := newSuggestServer(t, suggest000001, nil)
	defer srv.Close()
	if name := resolve(t, srv, "000001.SS"); name != "" {
		t.Fatalf("expected empty for .SS with no SH AStock, got %q", name)
	}
}

// 字母代码：大小写不敏感精确匹配，过滤 AAPL22 等模糊命中。
func TestNameResolverAlphaCodeExactMatch(t *testing.T) {
	srv := newSuggestServer(t, `{"QuotationCodeTable":{"Data":[
{"Code":"AAPL","Name":"苹果","Classify":"UsStock","QuoteID":"105.AAPL"},
{"Code":"AAPL22","Name":"Apple Inc Notes 2022","Classify":"UsStock","QuoteID":"105.AAPL22"}],"Status":0}}`, nil)
	defer srv.Close()
	if name := resolve(t, srv, "aapl"); name != "苹果" {
		t.Fatalf("expected 苹果, got %q", name)
	}
}
