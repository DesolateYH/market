package domain

import (
	"encoding/csv"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidTradeCSV marks a file this parser cannot read at all — as opposed to a
// readable file with bad rows in it, which comes back as []TradeCSVError so the
// caller can name the lines instead of rejecting everything with one message.
var ErrInvalidTradeCSV = errors.New("流水文件无法解析")

// TradeCSVRow is one parsed line together with the line number it came from.
//
// The line number is the file's own, not the row's index: blank lines and quoted
// newlines both make those two diverge, and an error pointing at the wrong line
// is worse than no line number at all.
type TradeCSVRow struct {
	Line  int
	Trade Trade
}

// TradeCSVError is one row that could not be read, with a reason in the user's
// language.
type TradeCSVError struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// tradeCSVAliases maps a normalized header cell onto the field it fills. Both the
// English names this app exports and the Chinese ones a broker exports are listed:
// most files will come straight out of a fund platform, and requiring a rename
// first would leave hand-typing as the only realistic way to build a ledger.
var tradeCSVAliases = map[string]string{
	"trade_date": "trade_date", "tradedate": "trade_date", "date": "trade_date",
	"交易日期": "trade_date", "日期": "trade_date", "成交日期": "trade_date", "确认日期": "trade_date",

	"side": "side", "type": "side", "direction": "side",
	"类型": "side", "交易类型": "side", "方向": "side", "业务类型": "side", "操作": "side",

	"code": "code", "fund_code": "code", "symbol": "code",
	"代码": "code", "基金代码": "code", "证券代码": "code", "标的代码": "code",

	"name": "name", "fund_name": "name",
	"名称": "name", "基金名称": "name", "证券名称": "name", "标的名称": "name",

	// portfolio is never imported — a row's book comes from the route. It is
	// recognized only so a file naming two different books can be refused: the
	// account-wide export carries this column, unknown columns are ignored, and
	// without the check that file merges five ledgers into one book on import.
	"portfolio": "portfolio", "组合": "portfolio", "组合名称": "portfolio",

	"amount": "amount", "money": "amount",
	"金额": "amount", "成交金额": "amount", "确认金额": "amount", "发生金额": "amount",

	"shares": "shares", "share": "shares", "quantity": "shares",
	"份额": "shares", "确认份额": "shares", "成交份额": "shares", "数量": "shares",

	"fee": "fee", "commission": "fee",
	"费用": "fee", "手续费": "fee", "佣金": "fee",

	"note": "note", "remark": "note", "memo": "note",
	"备注": "note", "摘要": "note", "说明": "note",
}

// tradeCSVSideAliases covers the wordings the same three sides appear under.
// 申购/赎回 is fund wording, 买入/卖出 is stock wording, and the English values are
// what this app's own export writes.
var tradeCSVSideAliases = map[string]TradeSide{
	"buy": TradeSideBuy, "买入": TradeSideBuy, "申购": TradeSideBuy, "认购": TradeSideBuy, "定投": TradeSideBuy,
	"sell": TradeSideSell, "卖出": TradeSideSell, "赎回": TradeSideSell,
	"dividend": TradeSideDividend, "分红": TradeSideDividend, "派息": TradeSideDividend, "红利": TradeSideDividend,
}

// tradeCSVDateLayouts are the separators a date arrives under. They are tried in
// order and the result is re-emitted in the canonical layout, so downstream
// validation only ever sees one shape.
var tradeCSVDateLayouts = []string{"2006-01-02", "2006/01/02", "20060102", "2006.01.02"}

// ParseTradeCSV turns a CSV file into ledger rows.
//
// It does format-level work only: shapes, aliases and types. Whether a date is in
// the future or an amount is within range is left to NormalizeTrade, which needs a
// clock this function deliberately does not take.
func ParseTradeCSV(raw string) ([]TradeCSVRow, []TradeCSVError, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")))
	// Rows are length-checked here instead, so that a short row becomes one named
	// bad line rather than aborting the whole file.
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("%w：文件是空的或不是 CSV", ErrInvalidTradeCSV)
	}
	columns := map[string]int{}
	for i, cell := range header {
		field, ok := tradeCSVAliases[normalizeTradeCSVHeader(cell)]
		if !ok {
			continue
		}
		// First column wins: a file with two 金额 columns is ambiguous, and silently
		// preferring the later one would pick whichever the exporter happened to
		// append.
		if _, seen := columns[field]; !seen {
			columns[field] = i
		}
	}
	var missing []string
	for _, required := range []string{"trade_date", "side", "code", "amount"} {
		if _, ok := columns[required]; !ok {
			missing = append(missing, tradeCSVFieldLabels[required])
		}
	}
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("%w：第一行必须是表头，且要包含 %s 列（也支持 trade_date/side/code/amount 这样的英文表头）",
			ErrInvalidTradeCSV, strings.Join(missing, "、"))
	}

	var rows []TradeCSVRow
	var bad []TradeCSVError
	// Distinct non-empty values seen in the portfolio column, if the file has one.
	books := map[string]bool{}
	for {
		record, err := reader.Read()
		if errors.Is(err, csv.ErrFieldCount) {
			// Unreachable with FieldsPerRecord = -1, but keep the branch honest.
			continue
		}
		if err != nil {
			break
		}
		line, _ := reader.FieldPos(0)
		if len(rows)+len(bad) >= MaxPortfolioTrades {
			return nil, nil, fmt.Errorf("%w：一个组合最多 %d 条流水，请拆分文件", ErrInvalidTradeCSV, MaxPortfolioTrades)
		}
		if isBlankRecord(record) {
			continue
		}
		if len(record) != len(header) {
			bad = append(bad, TradeCSVError{Line: line, Reason: fmt.Sprintf("这一行有 %d 列，表头有 %d 列，无法对应", len(record), len(header))})
			continue
		}
		trade, reason := tradeFromCSVRecord(record, columns)
		if reason != "" {
			bad = append(bad, TradeCSVError{Line: line, Reason: reason})
			continue
		}
		rows = append(rows, TradeCSVRow{Line: line, Trade: trade})
		if i, ok := columns["portfolio"]; ok && i < len(record) {
			if book := strings.TrimSpace(record[i]); book != "" {
				books[book] = true
			}
		}
	}
	// One book named is unambiguous: every row belongs to the portfolio being
	// imported into, whatever the column says. Two is the account-wide export,
	// and importing it here would amortize one book's buy against another's sale.
	if len(books) > 1 {
		names := make([]string, 0, len(books))
		for book := range books {
			names = append(names, book)
		}
		sort.Strings(names)
		return nil, nil, fmt.Errorf("%w：这个文件里有 %d 个组合（%s）——看起来是整账号导出的流水。请按组合拆分后分别导入，否则一本账的买入会去冲抵另一本账的卖出",
			ErrInvalidTradeCSV, len(books), strings.Join(names, "、"))
	}
	return rows, bad, nil
}

var tradeCSVFieldLabels = map[string]string{
	"trade_date": "交易日期", "side": "类型", "code": "代码", "amount": "金额",
}

func tradeFromCSVRecord(record []string, columns map[string]int) (Trade, string) {
	cell := func(field string) string {
		i, ok := columns[field]
		if !ok || i >= len(record) {
			return ""
		}
		return unescapeCSVSafeCell(strings.TrimSpace(record[i]))
	}

	date, ok := parseTradeCSVDate(cell("trade_date"))
	if !ok {
		return Trade{}, fmt.Sprintf("交易日期 %q 无法识别，支持 2026-07-01、2026/07/01、20260701", cell("trade_date"))
	}
	side, ok := tradeCSVSideAliases[strings.ToLower(cell("side"))]
	if !ok {
		return Trade{}, fmt.Sprintf("类型 %q 无法识别，支持 买入/卖出/分红（或 buy/sell/dividend）", cell("side"))
	}
	amount, ok := parseTradeCSVNumber(cell("amount"))
	if !ok {
		return Trade{}, fmt.Sprintf("金额 %q 不是数字", cell("amount"))
	}
	trade := Trade{
		Code:      cell("code"),
		Name:      cell("name"),
		Side:      side,
		TradeDate: date,
		Amount:    amount,
		Note:      cell("note"),
	}
	if raw := cell("fee"); raw != "" {
		fee, ok := parseTradeCSVNumber(raw)
		if !ok {
			return Trade{}, fmt.Sprintf("费用 %q 不是数字", raw)
		}
		trade.Fee = fee
	}
	// An empty cell means "not recorded" and has to stay nil. Defaulting it to 0
	// would hand the amortization a real share count of zero.
	if raw := cell("shares"); raw != "" {
		shares, ok := parseTradeCSVNumber(raw)
		if !ok {
			return Trade{}, fmt.Sprintf("份额 %q 不是数字", raw)
		}
		trade.Shares = &shares
	}
	return trade, ""
}

func normalizeTradeCSVHeader(cell string) string {
	cleaned := strings.TrimPrefix(strings.TrimSpace(cell), "\ufeff")
	cleaned = strings.NewReplacer(" ", "", " ", "", "	", "").Replace(cleaned)
	return strings.ToLower(cleaned)
}

// unescapeCSVSafeCell undoes csvSafeCell's apostrophe so this app's own export
// round-trips: a note of "=1+1" goes out as "'=1+1" to stop Excel executing it,
// and must come back as "=1+1" rather than gaining an apostrophe every trip. Only
// an apostrophe in front of one of the neutralized characters is removed, so a
// note that genuinely starts with one keeps it.
func unescapeCSVSafeCell(s string) string {
	if len(s) < 2 || s[0] != '\'' {
		return s
	}
	switch s[1] {
	case '=', '+', '-', '@', '\t', '\r':
		return s[1:]
	}
	return s
}

func parseTradeCSVDate(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	// A platform export often carries a time of day. The ledger is day-grained, so
	// drop it rather than reject the file over a column we would ignore anyway.
	if space := strings.IndexAny(trimmed, " T"); space > 0 {
		trimmed = trimmed[:space]
	}
	for _, layout := range tradeCSVDateLayouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.Format(tradeDateLayout), true
		}
	}
	return "", false
}

// parseTradeCSVNumber reads a money-ish cell. Thousands separators, a currency
// mark and a 元 suffix all appear in real broker exports and none of them change
// the value, so they are stripped rather than made the user's problem.
func parseTradeCSVNumber(raw string) (float64, bool) {
	cleaned := strings.NewReplacer(
		",", "", "，", "", " ", "", " ", "",
		"¥", "", "￥", "", "$", "", "元", "", "份", "",
	).Replace(strings.TrimSpace(raw))
	if cleaned == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func isBlankRecord(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}
