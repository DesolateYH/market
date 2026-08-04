package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"math"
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

func TestParseFundMobQuote(t *testing.T) {
	t.Run("maps NAV, day change and null intraday estimate", func(t *testing.T) {
		// Real shape from fundmobapi (2026-07-22): GSZ/GSZZL are null outside
		// trading hours; NAVCHGRT is the confirmed daily NAV change in percent.
		body := `{"Datas":[{"FCODE":"290008","SHORTNAME":"泰信发展主题混合","PDATE":"2026-07-21","NAV":"1.7500","ACCNAV":"2.1890","NAVCHGRT":"2.40","GSZ":null,"GSZZL":null,"GZTIME":null}],"ErrCode":0,"Success":true,"ErrMsg":null}`
		quote, err := parseFundMobQuote([]byte(body), "290008")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if quote.Code != "290008" || quote.Name != "泰信发展主题混合" {
			t.Fatalf("unexpected identity: %+v", quote)
		}
		if quote.NetValue != "1.7500" || quote.Date != "2026-07-21" || quote.PctChg != 2.40 {
			t.Fatalf("unexpected NAV fields: %+v", quote)
		}
		if quote.EstimateValue != "" || quote.EstimateGrowth != "" {
			t.Fatalf("null estimates must map to empty strings: %+v", quote)
		}
	})

	t.Run("keeps the cumulative net value the backtest divides by", func(t *testing.T) {
		// ACCNAV is the same basis as Data_ACWorthTrend, which is what a realized
		// return is computed on. Without it a pick's entry net value is unknown and
		// the pick can never be evaluated.
		body := `{"Datas":[{"FCODE":"290008","SHORTNAME":"泰信发展主题混合","PDATE":"2026-07-21","NAV":"1.7500","ACCNAV":"2.1890","NAVCHGRT":"2.40"}],"Success":true}`
		quote, err := parseFundMobQuote([]byte(body), "290008")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if quote.AccumulatedNetValue != "2.1890" {
			t.Fatalf("AccumulatedNetValue = %q, want 2.1890", quote.AccumulatedNetValue)
		}
	})

	t.Run("missing cumulative net value stays empty rather than zero", func(t *testing.T) {
		body := `{"Datas":[{"FCODE":"290008","SHORTNAME":"泰信发展主题混合","PDATE":"2026-07-21","NAV":"1.7500","ACCNAV":null}],"Success":true}`
		quote, err := parseFundMobQuote([]byte(body), "290008")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if quote.AccumulatedNetValue != "" {
			t.Fatalf("AccumulatedNetValue = %q, want empty", quote.AccumulatedNetValue)
		}
	})

	t.Run("keeps intraday estimate when present", func(t *testing.T) {
		body := `{"Datas":[{"FCODE":"290008","SHORTNAME":"泰信发展主题混合","PDATE":"2026-07-21","NAV":"1.7500","NAVCHGRT":"2.40","GSZ":"1.7621","GSZZL":"0.69"}],"Success":true}`
		quote, err := parseFundMobQuote([]byte(body), "290008")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if quote.EstimateValue != "1.7621" || quote.EstimateGrowth != "0.69" {
			t.Fatalf("unexpected estimates: %+v", quote)
		}
	})

	t.Run("unknown or non-fund code fails validation with ErrUnrecognizedCode", func(t *testing.T) {
		// The API answers Success=true with Datas:null for A-share and bogus codes.
		body := `{"Datas":null,"ErrCode":0,"Success":true,"ErrMsg":null}`
		_, err := parseFundMobQuote([]byte(body), "600519")
		if !errors.Is(err, domain.ErrUnrecognizedCode) {
			t.Fatalf("expected ErrUnrecognizedCode, got %v", err)
		}
	})

	t.Run("html error page fails with a parse error", func(t *testing.T) {
		if _, err := parseFundMobQuote([]byte("<html>页面未找到</html>"), "290008"); err == nil {
			t.Fatal("expected error for non-JSON body")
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
		{"NaN string is zero", "NaN", 0},
		{"Inf string is zero", "Inf", 0},
		{"Infinity string is zero", "Infinity", 0},
		{"positive-infinity float is zero", math.Inf(1), 0},
		{"negative-infinity float is zero", math.Inf(-1), 0},
		{"NaN float is zero", math.NaN(), 0},
		{"overflowing json.Number is zero", json.Number("1e400"), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := numberFromAny(tt.input); got != tt.want {
				t.Fatalf("numberFromAny(%#v) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
