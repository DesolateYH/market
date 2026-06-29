package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

func TestQuoteRejectsNonSixDigitNumericCode(t *testing.T) {
	provider := NewProvider(ProviderArgs{})

	_, err := provider.Quote(context.Background(), "11111", "")
	if err == nil {
		t.Fatal("expected error for 5-digit numeric code, got nil")
	}
	if !errors.Is(err, domain.ErrUnrecognizedCode) {
		t.Fatalf("expected ErrUnrecognizedCode, got %v", err)
	}
}

func TestQuoteRejectsEmptyCode(t *testing.T) {
	provider := NewProvider(ProviderArgs{})

	_, err := provider.Quote(context.Background(), "   ", "")
	if !errors.Is(err, domain.ErrInvalidHolding) {
		t.Fatalf("expected ErrInvalidHolding, got %v", err)
	}
}

// fakePingzhongdata mimics the relevant slices of an EastMoney pingzhongdata
// feed: name, trailing returns, manager, peer rank, scale, asset allocation and
// the net-value trend. Comments and unrelated vars are interleaved as in the
// real feed to exercise the scanner.
const fakePingzhongdata = `var fS_name = "易方达优质精选混合(QDII)";var fS_code = "110011";/*同类排名*/
var Data_currentFundManager = [{"id":"1","name":"张坤","star":4,"workTime":"13年又275天","fundSize":"416.72亿(4只基金)"}];
var syl_1n="-21.38";var syl_6y="-28.0";var syl_3y="-20.43";var syl_1y="-12.45";
var Data_netWorthTrend = [{"x":1213804800000,"y":1.0,"equityReturn":0,"unitMoney":""},{"x":1782403200000,"y":3.9126,"equityReturn":-1.76,"unitMoney":""}];
var Data_rateInSimilarType = [{"x":1357228800000,"y":27,"sc":"59"},{"x":1782403200000,"y":9,"sc":"9"}];
var Data_assetAllocation = {"series":[{"name":"股票占净比","type":null,"data":[93.15,93.6,94.39,93.96]},{"name":"债券占净比","type":null,"data":[0,0,0,0]},{"name":"现金占净比","type":null,"data":[8.02,5.99,6.16,6.57]}],"categories":["2025-06-30","2025-09-30","2025-12-31","2026-03-31"]};
var Data_fluctuationScale = {"categories":["2025-12-31","2026-03-31"],"series":[{"y":113.85,"mom":"-14.69%"},{"y":95.44,"mom":"-16.17%"}]};`

func TestParseFundDetailPerformanceAndName(t *testing.T) {
	detail := parseFundDetail(fakePingzhongdata)

	if detail.Name != "易方达优质精选混合(QDII)" {
		t.Fatalf("unexpected name %q", detail.Name)
	}
	if detail.Performance == nil {
		t.Fatal("expected performance, got nil")
	}
	if detail.Performance.Return1M != -12.45 {
		t.Errorf("Return1M = %v, want -12.45", detail.Performance.Return1M)
	}
	if detail.Performance.Return3M != -20.43 {
		t.Errorf("Return3M = %v, want -20.43", detail.Performance.Return3M)
	}
	if detail.Performance.Return6M != -28.0 {
		t.Errorf("Return6M = %v, want -28.0", detail.Performance.Return6M)
	}
	if detail.Performance.Return1Y != -21.38 {
		t.Errorf("Return1Y = %v, want -21.38", detail.Performance.Return1Y)
	}
}

func TestParseFundDetailProfile(t *testing.T) {
	profile := parseFundDetail(fakePingzhongdata).Profile
	if profile == nil {
		t.Fatal("expected profile, got nil")
	}
	if profile.Manager != "张坤" || profile.ManagerStar != 4 || profile.ManagerTenure != "13年又275天" {
		t.Errorf("unexpected manager fields: %+v", profile)
	}
	if profile.RankInCategory != 9 || profile.CategoryTotal != 9 {
		t.Errorf("rank = %d/%d, want 9/9", profile.RankInCategory, profile.CategoryTotal)
	}
	if profile.RankDate != "2026-06-26" {
		t.Errorf("rank date = %q, want 2026-06-26", profile.RankDate)
	}
	if profile.ScaleYi != 95.44 || profile.ScaleDate != "2026-03-31" {
		t.Errorf("scale = %v @ %q, want 95.44 @ 2026-03-31", profile.ScaleYi, profile.ScaleDate)
	}
	if profile.AssetAllocation == nil {
		t.Fatal("expected asset allocation, got nil")
	}
	if profile.AssetAllocation.StockPct != 93.96 || profile.AssetAllocation.CashPct != 6.57 {
		t.Errorf("allocation = %+v, want stock 93.96 / cash 6.57", profile.AssetAllocation)
	}
	if profile.AssetAllocation.Date != "2026-03-31" {
		t.Errorf("allocation date = %q, want 2026-03-31", profile.AssetAllocation.Date)
	}
	if len(profile.NetValueTrend) != 2 {
		t.Fatalf("net value trend len = %d, want 2", len(profile.NetValueTrend))
	}
	last := profile.NetValueTrend[len(profile.NetValueTrend)-1]
	if last.NetValue != 3.9126 || last.Date != "2026-06-26" {
		t.Errorf("last nav point = %+v, want 3.9126 @ 2026-06-26", last)
	}
}

func TestParseFundDetailNoData(t *testing.T) {
	detail := parseFundDetail(`var fS_name = "测试基金";`)
	if detail.Performance != nil {
		t.Errorf("expected nil performance, got %+v", detail.Performance)
	}
	if detail.Profile != nil {
		t.Errorf("expected nil profile, got %+v", detail.Profile)
	}
	if detail.Name != "测试基金" {
		t.Errorf("name = %q, want 测试基金", detail.Name)
	}
}

func TestExtractEastMoneyPayload(t *testing.T) {
	t.Run("extracts the JSON object from a jsonpgz wrapper", func(t *testing.T) {
		body := `jsonpgz({"fundcode":"001234","name":"测试基金","gsz":"1.23"});`
		got, err := extractEastMoneyPayload(body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := `{"fundcode":"001234","name":"测试基金","gsz":"1.23"}`
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps closing parenthesis inside a fund name", func(t *testing.T) {
		// EastMoney fund names can contain ASCII parentheses (e.g. QDII share classes).
		// A naive lazy regex would truncate at the first ')'.
		body := `jsonpgz({"fundcode":"001","name":"易方达(QDII)A"})`
		got, err := extractEastMoneyPayload(body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var data eastMoneyResponse
		if err := json.Unmarshal([]byte(got), &data); err != nil {
			t.Fatalf("payload is not valid JSON: %v (payload=%q)", err, got)
		}
		if data.Name != "易方达(QDII)A" {
			t.Fatalf("fund name truncated: got %q", data.Name)
		}
	})

	t.Run("returns an error when there is no JSON object", func(t *testing.T) {
		if _, err := extractEastMoneyPayload("<html>not found</html>"); err == nil {
			t.Fatal("expected error for body without a JSON object")
		}
	})
}

func TestNumberFromAny(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  float64
	}{
		{"float64 passes through", float64(12.5), 12.5},
		{"numeric string is parsed", "1.23", 1.23},
		{"numeric string with whitespace is parsed", " 4.5 ", 4.5},
		{"json.Number is parsed", json.Number("7.89"), 7.89},
		{"nil is zero", nil, 0},
		{"non-numeric string is zero", "n/a", 0},
		{"bool is zero", true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := numberFromAny(tt.input); got != tt.want {
				t.Fatalf("numberFromAny(%#v) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
