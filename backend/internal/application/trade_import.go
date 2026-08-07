package application

import (
	"context"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

// maxReportedTradeCSVErrors bounds the error listing in the response. The true
// count is reported separately, so a file where every line is wrong says "100 行
// 有问题" and shows the first few rather than shipping a hundred messages the user
// would have to scroll past to reach the button.
const maxReportedTradeCSVErrors = 20

// TradeImportResult is what both the dry run and the real import answer with.
//
// Parsed and Imported are separate because they differ in every interesting case:
// a dry run imports nothing, and a file with a bad row imports nothing either.
type TradeImportResult struct {
	Parsed   int  `json:"parsed"`
	Imported int  `json:"imported"`
	DryRun   bool `json:"dry_run"`
	// ErrorCount is every rejected row; Errors lists at most the first
	// maxReportedTradeCSVErrors of them.
	ErrorCount int                    `json:"error_count"`
	Errors     []domain.TradeCSVError `json:"errors,omitempty"`
	// DuplicateLines are rows the ledger already contains. They are a warning, not
	// a rejection — two buys of the same amount on the same day are legitimate —
	// but re-uploading a file is the easiest mistake to make here and a doubled
	// ledger still looks internally consistent afterwards.
	DuplicateLines []int `json:"duplicate_lines,omitempty"`
}

// ImportCSV replays a CSV file into the ledger.
//
// It is all-or-nothing on validation: if any row fails, nothing is written. A
// half-imported ledger is worse than no import, because every derived number —
// cost basis, realized P&L, net invested — would be confidently wrong with
// nothing on screen suggesting rows are missing.
//
// dryRun does the same work and skips the writes, which is what the UI shows
// before committing.
func (s *TradeService) ImportCSV(ctx context.Context, userID, portfolioID, raw string, dryRun bool) (TradeImportResult, error) {
	if err := s.requirePortfolio(ctx, userID, portfolioID); err != nil {
		return TradeImportResult{}, err
	}
	parsed, badRows, err := domain.ParseTradeCSV(raw)
	if err != nil {
		return TradeImportResult{}, err
	}

	result := TradeImportResult{Parsed: len(parsed), DryRun: dryRun}
	failures := append([]domain.TradeCSVError{}, badRows...)

	now := s.now()
	normalized := make([]domain.Trade, 0, len(parsed))
	for _, row := range parsed {
		trade, err := domain.NormalizeTrade(domain.Trade{
			PortfolioID: portfolioID,
			Code:        row.Trade.Code,
			Name:        row.Trade.Name,
			Side:        row.Trade.Side,
			TradeDate:   row.Trade.TradeDate,
			Amount:      row.Trade.Amount,
			Shares:      row.Trade.Shares,
			Fee:         row.Trade.Fee,
			Note:        row.Trade.Note,
		}, now)
		if err != nil {
			failures = append(failures, domain.TradeCSVError{Line: row.Line, Reason: trimTradeErrPrefix(err)})
			continue
		}
		normalized = append(normalized, trade)
	}

	// Sort by line so the listing reads top-to-bottom: parse failures and
	// validation failures are collected in two passes and would otherwise interleave
	// by phase rather than by position in the file.
	sortTradeCSVErrorsByLine(failures)
	result.ErrorCount = len(failures)
	if len(failures) > maxReportedTradeCSVErrors {
		failures = failures[:maxReportedTradeCSVErrors]
	}
	result.Errors = failures
	if result.ErrorCount > 0 {
		return result, nil
	}

	existing, err := s.trades.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return TradeImportResult{}, err
	}
	seen := make(map[string]bool, len(existing))
	for _, trade := range existing {
		seen[tradeIdentity(trade)] = true
	}
	for i, trade := range normalized {
		if seen[tradeIdentity(trade)] {
			result.DuplicateLines = append(result.DuplicateLines, parsed[i].Line)
		}
	}

	count, err := s.trades.CountByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return TradeImportResult{}, err
	}
	if count+len(normalized) > domain.MaxPortfolioTrades {
		return TradeImportResult{}, fmt.Errorf("%w：导入后会有 %d 条流水，超过上限 %d，请先清理旧记录或拆分文件",
			domain.ErrInvalidTrade, count+len(normalized), domain.MaxPortfolioTrades)
	}
	if dryRun {
		return result, nil
	}

	// Row by row, in file order: the repository stamps created_at itself and that
	// stamp is the same-day amortization tie-breaker, so the order rows go in is the
	// order they will be replayed in.
	for _, trade := range normalized {
		if _, err := s.trades.Create(ctx, userID, trade); err != nil {
			// Say how far it got. The rows already in are real and the user has to
			// know the ledger is part-written before they retry the same file.
			return result, fmt.Errorf("导入到第 %d 条时失败，前面的记录已经写入，请核对后再导入剩余部分：%w",
				result.Imported+1, err)
		}
		result.Imported++
	}
	return result, nil
}

// tradeIdentity is what makes two rows "the same trade" for the duplicate warning.
// The note is deliberately out: re-exporting and re-importing must still match,
// and a user who retyped a note has not made it a different trade.
func tradeIdentity(t domain.Trade) string {
	shares := "-"
	if t.Shares != nil {
		shares = fmt.Sprintf("%.6f", *t.Shares)
	}
	return fmt.Sprintf("%s|%s|%s|%.4f|%s|%.4f", t.TradeDate, t.Side, t.Code, t.Amount, shares, t.Fee)
}

// trimTradeErrPrefix drops the "交易流水无效：" sentinel wording. Each message is
// already shown against its line number, so repeating the same prefix twenty times
// buries the part that differs.
func trimTradeErrPrefix(err error) string {
	msg := err.Error()
	if _, after, found := strings.Cut(msg, "："); found {
		return after
	}
	return msg
}

func sortTradeCSVErrorsByLine(errs []domain.TradeCSVError) {
	for i := 1; i < len(errs); i++ {
		for j := i; j > 0 && errs[j].Line < errs[j-1].Line; j-- {
			errs[j], errs[j-1] = errs[j-1], errs[j]
		}
	}
}
