package domain

import (
	"strings"
	"testing"
)

func TestParseTradeCSVReadsWhatTheExporterWrote(t *testing.T) {
	raw := "\ufeff" + `trade_date,side,code,name,amount,shares,fee,note
2026-07-01,buy,005827,易方达蓝筹,1000,812.34,1.5,定投
2026-07-05,sell,005827,,900,400,,
`
	rows, bad, err := ParseTradeCSV(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(bad) != 0 {
		t.Fatalf("unexpected row errors: %+v", bad)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	first := rows[0]
	if first.Line != 2 {
		t.Fatalf("expected the file line number (header is line 1), got %d", first.Line)
	}
	if first.Trade.Code != "005827" || first.Trade.Name != "易方达蓝筹" || first.Trade.Side != TradeSideBuy {
		t.Fatalf("unexpected row: %+v", first.Trade)
	}
	if first.Trade.Amount != 1000 || first.Trade.Fee != 1.5 || first.Trade.Note != "定投" {
		t.Fatalf("unexpected numbers: %+v", first.Trade)
	}
	if first.Trade.Shares == nil || *first.Trade.Shares != 812.34 {
		t.Fatalf("expected the share count, got %v", first.Trade.Shares)
	}
}

// The empty cell is the whole reason this parser exists rather than a generic one:
// "not recorded" has to stay distinct from 0, because 0 is a real share count and
// the cost amortization divides by it.
func TestParseTradeCSVKeepsAnEmptySharesCellNil(t *testing.T) {
	rows, bad, err := ParseTradeCSV("trade_date,side,code,amount,shares\n2026-07-01,buy,005827,1000,\n")
	if err != nil || len(bad) != 0 {
		t.Fatalf("parse: %v %+v", err, bad)
	}
	if rows[0].Trade.Shares != nil {
		t.Fatalf("expected nil shares, got %v", *rows[0].Trade.Shares)
	}
	// A missing fee column is 0, not an error: the fee is genuinely optional.
	if rows[0].Trade.Fee != 0 {
		t.Fatalf("expected no fee, got %v", rows[0].Trade.Fee)
	}
}

// A broker's own export is what most people will feed this, and it is Chinese,
// comma-grouped and yuan-suffixed. Rejecting it would leave hand-typing as the
// only way to build a ledger, which is the thing the import exists to replace.
func TestParseTradeCSVAcceptsAChineseBrokerStyleFile(t *testing.T) {
	raw := `交易日期,类型,代码,名称,金额,份额,手续费,备注
2026/07/01,买入,005827,易方达蓝筹,"1,000.00",812.34,¥1.50,首次
20260705,卖出,005827,易方达蓝筹,900元,400,,止盈
2026-07-06,分红,005827,易方达蓝筹,12.30,,,
`
	rows, bad, err := ParseTradeCSV(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(bad) != 0 {
		t.Fatalf("unexpected row errors: %+v", bad)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}
	if rows[0].Trade.Amount != 1000 || rows[0].Trade.Fee != 1.5 {
		t.Fatalf("expected the grouped amount and the yuan-marked fee parsed: %+v", rows[0].Trade)
	}
	if rows[1].Trade.TradeDate != "2026-07-05" || rows[1].Trade.Side != TradeSideSell {
		t.Fatalf("expected the compact date and Chinese side normalized: %+v", rows[1].Trade)
	}
	if rows[1].Trade.Amount != 900 {
		t.Fatalf("expected the 元 suffix stripped, got %v", rows[1].Trade.Amount)
	}
	if rows[2].Trade.Side != TradeSideDividend {
		t.Fatalf("expected 分红 recognized, got %q", rows[2].Trade.Side)
	}
}

// Row errors carry the file's own line number. "Row 3 is bad" sends the user to
// the wrong line the moment a blank line or a quoted newline appears above it.
func TestParseTradeCSVReportsBadRowsByFileLine(t *testing.T) {
	raw := `trade_date,side,code,amount
2026-07-01,buy,005827,1000

2026-07-02,transfer,005827,500
not-a-date,buy,005827,500
`
	rows, bad, err := ParseTradeCSV(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected only the good row, got %d", len(rows))
	}
	if len(bad) != 2 {
		t.Fatalf("expected 2 row errors, got %+v", bad)
	}
	if bad[0].Line != 4 || bad[1].Line != 5 {
		t.Fatalf("expected file lines 4 and 5, got %+v", bad)
	}
	for _, e := range bad {
		if e.Reason == "" {
			t.Fatalf("a rejected row needs a reason: %+v", bad)
		}
	}
}

func TestParseTradeCSVRejectsAFileWithoutTheColumnsItNeeds(t *testing.T) {
	for name, raw := range map[string]string{
		"empty":         "",
		"header only":   "trade_date,side,code,amount\n",
		"no amount":     "trade_date,side,code\n2026-07-01,buy,005827\n",
		"no header row": "2026-07-01,buy,005827,1000\n",
	} {
		rows, _, err := ParseTradeCSV(raw)
		if name == "header only" {
			// A header with no data rows is a legible file with nothing in it, which
			// is a different message from a file we cannot read at all.
			if err == nil && len(rows) != 0 {
				t.Fatalf("%s: expected no rows, got %d", name, len(rows))
			}
			continue
		}
		if err == nil {
			t.Fatalf("%s: expected a file-level error, got %d rows", name, len(rows))
		}
	}
}

// Ragged rows are what a hand-edited file looks like. A short row must not
// silently shift every value one column left.
func TestParseTradeCSVRejectsRaggedRowsInsteadOfShiftingColumns(t *testing.T) {
	raw := "trade_date,side,code,amount,note\n2026-07-01,buy,005827,1000\n"
	rows, bad, err := ParseTradeCSV(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 0 || len(bad) != 1 {
		t.Fatalf("expected the ragged row rejected, got rows=%d bad=%+v", len(rows), bad)
	}
}

func TestParseTradeCSVRefusesAFileLargerThanTheLedgerCap(t *testing.T) {
	raw := "trade_date,side,code,amount\n"
	for i := 0; i <= MaxPortfolioTrades; i++ {
		raw += "2026-07-01,buy,005827,100\n"
	}
	if _, _, err := ParseTradeCSV(raw); err == nil {
		t.Fatal("expected an oversized file rejected before it is all parsed")
	}
}

// The account-wide export stacks every book into one file with a 组合 column.
// Unknown columns are ignored, so without this guard that file imports cleanly
// into a single book — silently merging five ledgers, which then amortize one
// book's buy against another's sale. That is the one thing this app's realized
// P&L is built to never do.
func TestParseTradeCSVRefusesAFileCoveringMoreThanOneBook(t *testing.T) {
	_, _, err := ParseTradeCSV("组合,交易日期,方向,代码,金额\n" +
		"核心组合,2026-07-01,买入,005827,1000\n" +
		"卫星组合,2026-07-02,买入,110022,500\n")
	if err == nil {
		t.Fatal("expected a file spanning two books to be refused")
	}
	if !strings.Contains(err.Error(), "组合") {
		t.Fatalf("the error has to say what is wrong: %v", err)
	}
}

// One book's worth of the account-wide file is unambiguous: every row belongs to
// the portfolio being imported into, whatever the column says.
func TestParseTradeCSVAcceptsAFileWithOneBookNamed(t *testing.T) {
	rows, bad, err := ParseTradeCSV("组合,交易日期,方向,代码,金额\n" +
		"核心组合,2026-07-01,买入,005827,1000\n" +
		"核心组合,2026-07-02,卖出,005827,600\n")
	if err != nil {
		t.Fatalf("ParseTradeCSV: %v", err)
	}
	if len(bad) != 0 || len(rows) != 2 {
		t.Fatalf("rows=%d bad=%+v", len(rows), bad)
	}
}

// An empty cell in the column is not a second book.
func TestParseTradeCSVIgnoresBlankBookCells(t *testing.T) {
	rows, _, err := ParseTradeCSV("组合,交易日期,方向,代码,金额\n" +
		"核心组合,2026-07-01,买入,005827,1000\n" +
		",2026-07-02,卖出,005827,600\n")
	if err != nil {
		t.Fatalf("ParseTradeCSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
}
