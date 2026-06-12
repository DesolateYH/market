package marketdata

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeQuoteProvider struct {
	quote domain.AssetQuote
	err   error
}

func (f fakeQuoteProvider) Quote(_ context.Context, code string, _ string) (domain.AssetQuote, error) {
	if f.err != nil {
		return domain.AssetQuote{}, f.err
	}
	f.quote.Code = code
	return f.quote, nil
}

func TestFundETFValidatorRequiresSixDigitFundQuote(t *testing.T) {
	validator := NewFundETFValidator(fakeQuoteProvider{quote: domain.AssetQuote{Source: "EastMoney", Name: "沪深300ETF", NetValue: "1.23"}})
	quote, ok, err := validator.ValidateFundOrETF(context.Background(), "510300", "")
	if err != nil || !ok {
		t.Fatalf("expected valid fund quote, ok=%v err=%v", ok, err)
	}
	if quote.Code != "510300" {
		t.Fatalf("unexpected quote: %+v", quote)
	}

	if _, ok, err := validator.ValidateFundOrETF(context.Background(), "AAPL", ""); err != nil || ok {
		t.Fatalf("expected non-six-digit code to be rejected without provider error, ok=%v err=%v", ok, err)
	}

	failing := NewFundETFValidator(fakeQuoteProvider{err: errors.New("not found")})
	if _, ok, err := failing.ValidateFundOrETF(context.Background(), "510300", ""); err == nil || ok {
		t.Fatalf("expected failed quote validation, ok=%v err=%v", ok, err)
	}
}
