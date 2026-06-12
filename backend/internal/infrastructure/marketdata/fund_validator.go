package marketdata

import (
	"context"
	"fmt"
	"regexp"

	"market-backend/internal/domain"
)

type FundQuoteProvider interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

type FundETFValidator struct {
	provider FundQuoteProvider
}

func NewFundETFValidator(provider FundQuoteProvider) FundETFValidator {
	return FundETFValidator{provider: provider}
}

func (v FundETFValidator) ValidateFundOrETF(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, bool, error) {
	normalizedCode := domain.NormalizeCode(code)
	if matched, _ := regexp.MatchString(`^\d{6}$`, normalizedCode); !matched {
		return domain.AssetQuote{}, false, nil
	}
	quote, err := v.provider.Quote(ctx, normalizedCode, tushareToken)
	if err != nil {
		return domain.AssetQuote{}, false, fmt.Errorf("validate fund/ETF %s: %w", normalizedCode, err)
	}
	if quote.Code == "" {
		quote.Code = normalizedCode
	}
	return quote, true, nil
}
