package domain

import (
	"errors"
	"testing"
	"time"
)

func fixedToday() time.Time {
	return time.Date(2026, 8, 4, 10, 0, 0, 0, marketZone())
}

func validTrade() Trade {
	return Trade{
		PortfolioID: "p1",
		Code:        "  005827  ",
		Side:        TradeSideBuy,
		TradeDate:   "2026-07-01",
		Amount:      1000,
	}
}

func TestNormalizeTradeTrimsAndUppercasesCode(t *testing.T) {
	in := validTrade()
	in.Code = " 600519.sh "
	in.Name = "  贵州茅台  "
	out, err := NormalizeTrade(in, fixedToday())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Code != "600519.SH" {
		t.Fatalf("expected normalized code, got %q", out.Code)
	}
	if out.Name != "贵州茅台" {
		t.Fatalf("expected trimmed name, got %q", out.Name)
	}
}

func TestNormalizeTradeRejectsBadInput(t *testing.T) {
	shares := func(v float64) *float64 { return &v }
	cases := map[string]func(*Trade){
		"empty code":       func(tr *Trade) { tr.Code = "   " },
		"unknown side":     func(tr *Trade) { tr.Side = "transfer" },
		"empty side":       func(tr *Trade) { tr.Side = "" },
		"zero amount":      func(tr *Trade) { tr.Amount = 0 },
		"negative amount":  func(tr *Trade) { tr.Amount = -1 },
		"huge amount":      func(tr *Trade) { tr.Amount = MaxMoneyAmount * 2 },
		"negative fee":     func(tr *Trade) { tr.Fee = -0.01 },
		"huge fee":         func(tr *Trade) { tr.Fee = MaxMoneyAmount * 2 },
		"zero shares":      func(tr *Trade) { tr.Shares = shares(0) },
		"negative shares":  func(tr *Trade) { tr.Shares = shares(-5) },
		"no date":          func(tr *Trade) { tr.TradeDate = "" },
		"slashes in date":  func(tr *Trade) { tr.TradeDate = "2026/07/01" },
		"impossible date":  func(tr *Trade) { tr.TradeDate = "2026-02-31" },
		"prehistoric date": func(tr *Trade) { tr.TradeDate = "1949-10-01" },
		"dividend shares":  func(tr *Trade) { tr.Side = TradeSideDividend; tr.Shares = shares(100) },
	}
	for name, mutate := range cases {
		in := validTrade()
		mutate(&in)
		if _, err := NormalizeTrade(in, fixedToday()); err == nil {
			t.Fatalf("%s: expected an error", name)
		} else if !errors.Is(err, ErrInvalidTrade) {
			t.Fatalf("%s: expected ErrInvalidTrade, got %v", name, err)
		}
	}
}

// A trade dated in the future is always a typo (2206 for 2026), and it silently
// poisons every window-based total — "本月已实现盈亏" would keep counting a row
// nobody can explain. Cheaper to reject at the door than to explain later.
func TestNormalizeTradeRejectsFutureDate(t *testing.T) {
	in := validTrade()
	in.TradeDate = "2026-08-05"
	if _, err := NormalizeTrade(in, fixedToday()); err == nil {
		t.Fatal("expected a future trade date to be rejected")
	}
}

// Today itself must pass: the common case is recording a trade the evening of
// the day it filled, and the exchange day is the one the user sees in the app.
func TestNormalizeTradeAcceptsToday(t *testing.T) {
	in := validTrade()
	in.TradeDate = "2026-08-04"
	if _, err := NormalizeTrade(in, fixedToday()); err != nil {
		t.Fatalf("expected today to be accepted, got %v", err)
	}
}

// The server may run in UTC while the user is on exchange time. At 07:00 UTC on
// the 4th it is already the 4th in Shanghai, so a trade dated the 4th must not
// be called "future" just because the process clock is in another zone.
func TestNormalizeTradeUsesExchangeDayNotServerDay(t *testing.T) {
	utcMorning := time.Date(2026, 8, 4, 1, 0, 0, 0, time.UTC) // 09:00 Shanghai
	in := validTrade()
	in.TradeDate = "2026-08-04"
	if _, err := NormalizeTrade(in, utcMorning); err != nil {
		t.Fatalf("expected the exchange day to be used, got %v", err)
	}
}

func TestTradePriceOnlyWhenSharesRecorded(t *testing.T) {
	in := validTrade()
	if _, ok := in.Price(); ok {
		t.Fatal("expected no price without shares")
	}
	shares := 500.0
	in.Shares = &shares
	price, ok := in.Price()
	if !ok {
		t.Fatal("expected a price once shares are recorded")
	}
	if price != 2.0 {
		t.Fatalf("expected 1000/500 = 2.0, got %v", price)
	}
}

func TestTradeSideLabelsAreChinese(t *testing.T) {
	want := map[TradeSide]string{
		TradeSideBuy:      "买入",
		TradeSideSell:     "卖出",
		TradeSideDividend: "分红",
	}
	for side, label := range want {
		if got := side.Label(); got != label {
			t.Fatalf("%s: expected %q, got %q", side, label, got)
		}
		if !side.Valid() {
			t.Fatalf("%s: expected Valid()", side)
		}
	}
	if TradeSide("split").Valid() {
		t.Fatal("expected an unknown side to be invalid")
	}
	if TradeSide("split").Label() != "split" {
		t.Fatal("expected an unknown side to render as itself rather than blank")
	}
}
