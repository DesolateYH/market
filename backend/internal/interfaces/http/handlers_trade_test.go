package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeTradeUseCase struct {
	view         application.TradeLedgerView
	createErr    error
	listErr      error
	updateErr    error
	deleteErr    error
	lastCreate   application.TradeCommand
	lastUpdate   application.TradeCommand
	lastID       string
	portfolio    string
	applyResult  application.CostBasisApplyResult
	applyErr     error
	importResult application.TradeImportResult
	importErr    error
	exportRows   []application.TradeExportRow
	exportErr    error
	byCode       []application.CodeRealized
	byCodeErr    error
	lastCSV      string
	lastDryRun   bool
	realized     []application.PortfolioRealized
	realizedErr  error
	markView     application.MarkToMarketView
	markResult   application.MarkToMarketResult
	markErr      error
	markApplied  bool
}

func (f *fakeTradeUseCase) RealizedByPortfolio(_ context.Context, _ string) ([]application.PortfolioRealized, error) {
	return f.realized, f.realizedErr
}

func (f *fakeTradeUseCase) ExportAll(_ context.Context, _ string) ([]application.TradeExportRow, error) {
	return f.exportRows, f.exportErr
}

func (f *fakeTradeUseCase) RealizedByCode(_ context.Context, _ string) ([]application.CodeRealized, error) {
	return f.byCode, f.byCodeErr
}

func (f *fakeTradeUseCase) Create(_ context.Context, _, portfolioID string, cmd application.TradeCommand) (string, error) {
	f.portfolio = portfolioID
	f.lastCreate = cmd
	if f.createErr != nil {
		return "", f.createErr
	}
	return "t1", nil
}

func (f *fakeTradeUseCase) List(_ context.Context, _, portfolioID string) (application.TradeLedgerView, error) {
	f.portfolio = portfolioID
	return f.view, f.listErr
}

func (f *fakeTradeUseCase) Update(_ context.Context, _, id string, cmd application.TradeCommand) error {
	f.lastID = id
	f.lastUpdate = cmd
	return f.updateErr
}

func (f *fakeTradeUseCase) Delete(_ context.Context, _, id string) error {
	f.lastID = id
	return f.deleteErr
}

func (f *fakeTradeUseCase) ApplyCostBasis(_ context.Context, _, portfolioID string) (application.CostBasisApplyResult, error) {
	f.portfolio = portfolioID
	return f.applyResult, f.applyErr
}

func (f *fakeTradeUseCase) ImportCSV(_ context.Context, _, portfolioID, raw string, dryRun bool) (application.TradeImportResult, error) {
	f.portfolio = portfolioID
	f.lastCSV = raw
	f.lastDryRun = dryRun
	return f.importResult, f.importErr
}

func (f *fakeTradeUseCase) MarkToMarketPreview(_ context.Context, _, portfolioID string) (application.MarkToMarketView, error) {
	f.portfolio = portfolioID
	return f.markView, f.markErr
}

func (f *fakeTradeUseCase) ApplyMarkToMarket(_ context.Context, _, portfolioID string) (application.MarkToMarketResult, error) {
	f.portfolio = portfolioID
	f.markApplied = true
	return f.markResult, f.markErr
}

func tradeRouter(uc *fakeTradeUseCase) http.Handler {
	return newTestRouter(RouterArgs{
		TradeHandler:   NewTradeHandler(uc),
		AllowedOrigins: []string{"*"},
	})
}

func sendTradeJSON(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestTradeHandlerListReturnsTradesAndBasis(t *testing.T) {
	cost := 1002.0
	uc := &fakeTradeUseCase{view: application.TradeLedgerView{
		Trades: []domain.Trade{{ID: "t1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000}},
		Basis: domain.LedgerBasis{
			ByCode:      []domain.CodeBasis{{Code: "005827", RemainingCost: &cost}},
			NetInvested: 1002,
		},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/trades", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.portfolio != "p1" {
		t.Fatalf("expected the portfolio from the path, got %q", uc.portfolio)
	}
	var body struct {
		Trades []map[string]any `json:"trades"`
		Basis  struct {
			ByCode      []map[string]any `json:"by_code"`
			NetInvested float64          `json:"net_invested"`
		} `json:"basis"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if len(body.Trades) != 1 || body.Trades[0]["code"] != "005827" {
		t.Fatalf("unexpected trades: %v", body.Trades)
	}
	if body.Basis.NetInvested != 1002 || len(body.Basis.ByCode) != 1 {
		t.Fatalf("unexpected basis: %+v", body.Basis)
	}
	if body.Basis.ByCode[0]["remaining_cost"] != 1002.0 {
		t.Fatalf("expected the cost in the response, got %v", body.Basis.ByCode[0])
	}
}

// A missing or foreign portfolio must be 404, not an empty 200: an empty ledger
// and a portfolio that is gone look identical otherwise, so a stale link reads as
// "you have no trades".
func TestTradeHandlerListIs404ForAnUnknownPortfolio(t *testing.T) {
	uc := &fakeTradeUseCase{listErr: application.ErrPortfolioNotFound}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/missing/trades", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want 404", rec.Code, rec.Body.String())
	}
}

func TestTradeHandlerCreateReturns201AndTheID(t *testing.T) {
	uc := &fakeTradeUseCase{}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades",
		`{"code":"005827","name":"易方达蓝筹","side":"buy","trade_date":"2026-07-01","amount":1000,"shares":812.34,"fee":1.5,"note":"定投"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.ID != "t1" {
		t.Fatalf("expected the new id, got %q", body.ID)
	}
	if uc.lastCreate.Side != domain.TradeSideBuy || uc.lastCreate.Amount != 1000 || uc.lastCreate.Fee != 1.5 {
		t.Fatalf("unexpected command: %+v", uc.lastCreate)
	}
	if uc.lastCreate.Shares == nil || *uc.lastCreate.Shares != 812.34 {
		t.Fatalf("expected shares carried through, got %v", uc.lastCreate.Shares)
	}
}

// An omitted shares key has to stay nil across the boundary. Bound to a float64 it
// would arrive as 0 — a real share count that the amortization would divide by.
func TestTradeHandlerCreateKeepsOmittedSharesNil(t *testing.T) {
	uc := &fakeTradeUseCase{}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades",
		`{"code":"005827","side":"buy","trade_date":"2026-07-01","amount":1000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.lastCreate.Shares != nil {
		t.Fatalf("expected nil shares, got %v", *uc.lastCreate.Shares)
	}
}

// An explicit null must also mean "clear it", which is how the edit form removes a
// share count the user typed by mistake.
func TestTradeHandlerUpdateAcceptsAnExplicitNullShares(t *testing.T) {
	uc := &fakeTradeUseCase{}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPut, "/api/trades/t1",
		`{"code":"005827","side":"sell","trade_date":"2026-07-05","amount":900,"shares":null}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.lastID != "t1" {
		t.Fatalf("expected the trade id from the path, got %q", uc.lastID)
	}
	if uc.lastUpdate.Shares != nil {
		t.Fatalf("expected shares cleared, got %v", *uc.lastUpdate.Shares)
	}
}

func TestTradeHandlerMapsValidationTo400(t *testing.T) {
	uc := &fakeTradeUseCase{createErr: domain.ErrInvalidTrade}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades",
		`{"code":"005827","side":"buy","trade_date":"2026-07-01","amount":0}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("交易流水无效")) {
		t.Fatalf("expected the Chinese reason to reach the caller, got %s", rec.Body.String())
	}
}

func TestTradeHandlerDeleteIs204AndMissingIs404(t *testing.T) {
	uc := &fakeTradeUseCase{}
	req := httptest.NewRequest(http.MethodDelete, "/api/trades/t1", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	gone := &fakeTradeUseCase{deleteErr: repository.ErrNotFound}
	req = httptest.NewRequest(http.MethodDelete, "/api/trades/t1", nil)
	rec = httptest.NewRecorder()
	tradeRouter(gone).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestTradeHandlerRejectsAMalformedBody(t *testing.T) {
	rec := sendTradeJSON(t, tradeRouter(&fakeTradeUseCase{}), http.MethodPost, "/api/portfolios/p1/trades", `{"amount":`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	// The decoder's Go-internal text must not reach the user.
	if bytes.Contains(rec.Body.Bytes(), []byte("json:")) {
		t.Fatalf("leaked decoder detail: %s", rec.Body.String())
	}
}

func TestTradeHandlerApplyCostBasisReportsWhatItTouched(t *testing.T) {
	uc := &fakeTradeUseCase{applyResult: application.CostBasisApplyResult{
		Applied:  2,
		Skipped:  []application.SkippedCode{{Code: "110022", Reason: "有卖出记录但缺少份额，无法摊销成本"}},
		NoLedger: []string{"600519.SH"},
	}}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades/apply-cost", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.portfolio != "p1" {
		t.Fatalf("expected the portfolio from the path, got %q", uc.portfolio)
	}
	var body struct {
		Applied  int      `json:"applied"`
		NoLedger []string `json:"no_ledger"`
		Skipped  []struct {
			Code   string `json:"code"`
			Reason string `json:"reason"`
		} `json:"skipped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.Applied != 2 || len(body.Skipped) != 1 || body.Skipped[0].Reason == "" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if len(body.NoLedger) != 1 || body.NoLedger[0] != "600519.SH" {
		t.Fatalf("expected the un-ledgered holding named, got %v", body.NoLedger)
	}
}

// The export has to round-trip back through the importer, so the two things a
// naive writer gets wrong are pinned here: an unrecorded share count must stay an
// empty cell (0 is a real share count that would drive the amortization), and the
// note must survive Excel's formula interpretation.
func TestTradeHandlerExportsCSVTheImporterCanReadBack(t *testing.T) {
	shares := 812.34
	uc := &fakeTradeUseCase{view: application.TradeLedgerView{Trades: []domain.Trade{
		{ID: "t2", Code: "005827", Name: "易方达蓝筹", Side: domain.TradeSideBuy, TradeDate: "2026-07-02", Amount: 1000, Fee: 1.5, Note: "=SUM(A1)"},
		{ID: "t1", Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-07-01", Amount: 900, Shares: &shares},
	}}}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/trades/export", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.portfolio != "p1" {
		t.Fatalf("expected the portfolio from the path, got %q", uc.portfolio)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
		t.Fatalf("content-type=%q", got)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("expected an attachment, got %q", rec.Header().Get("Content-Disposition"))
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatalf("expected a BOM so Excel reads the Chinese names, got %q", body[:12])
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatalf("parse: %v (%s)", err, body)
	}
	if len(rows) != 3 {
		t.Fatalf("expected a header and two rows, got %d: %v", len(rows), rows)
	}
	if strings.Join(rows[0], ",") != "trade_date,side,code,name,amount,shares,fee,note" {
		t.Fatalf("unexpected header: %v", rows[0])
	}
	// Oldest first: the importer replays rows in file order, and same-day buys must
	// amortize before the sells they funded.
	if rows[1][0] != "2026-07-01" || rows[2][0] != "2026-07-02" {
		t.Fatalf("expected oldest-first rows, got %v then %v", rows[1], rows[2])
	}
	if rows[1][5] != "812.34" {
		t.Fatalf("expected the recorded share count, got %q", rows[1][5])
	}
	if rows[2][5] != "" {
		t.Fatalf("an unrecorded share count must export blank, not %q", rows[2][5])
	}
	if !strings.HasPrefix(rows[2][7], "'=") {
		t.Fatalf("expected the formula-looking note neutralized, got %q", rows[2][7])
	}
}

func TestTradeHandlerExportIs404ForAnUnknownPortfolio(t *testing.T) {
	uc := &fakeTradeUseCase{listErr: application.ErrPortfolioNotFound}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/missing/trades/export", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestTradeHandlerImportPassesTheFileAndTheDryRunFlagThrough(t *testing.T) {
	uc := &fakeTradeUseCase{importResult: application.TradeImportResult{Parsed: 2, Imported: 0, DryRun: true}}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades/import",
		`{"csv":"trade_date,side,code,amount\n2026-07-01,buy,005827,1000\n","dry_run":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.portfolio != "p1" || !uc.lastDryRun {
		t.Fatalf("expected portfolio p1 and a dry run, got %q/%v", uc.portfolio, uc.lastDryRun)
	}
	if !strings.Contains(uc.lastCSV, "2026-07-01") {
		t.Fatalf("expected the file body forwarded, got %q", uc.lastCSV)
	}
}

// A file with bad rows is a 400, but it still carries the full result: the UI
// needs the line numbers to tell the user which rows to fix, and a flat error
// string would force it to re-parse the file to find out.
func TestTradeHandlerImportAnswers400WithTheOffendingLines(t *testing.T) {
	uc := &fakeTradeUseCase{importResult: application.TradeImportResult{
		Parsed:     3,
		ErrorCount: 2,
		Errors: []domain.TradeCSVError{
			{Line: 4, Reason: "金额必须大于 0"},
			{Line: 7, Reason: "交易日期不能晚于今天"},
		},
	}}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades/import", `{"csv":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	var body struct {
		ErrorCount int `json:"error_count"`
		Errors     []struct {
			Line   int    `json:"line"`
			Reason string `json:"reason"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.ErrorCount != 2 || len(body.Errors) != 2 || body.Errors[0].Line != 4 {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestTradeHandlerImportMapsAnUnreadableFileTo400(t *testing.T) {
	uc := &fakeTradeUseCase{importErr: domain.ErrInvalidTradeCSV}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/p1/trades/import", `{"csv":"nope"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("流水文件无法解析")) {
		t.Fatalf("expected the Chinese reason, got %s", rec.Body.String())
	}
}

func TestTradeHandlerApplyCostBasisIs404ForAnUnknownPortfolio(t *testing.T) {
	uc := &fakeTradeUseCase{applyErr: application.ErrPortfolioNotFound}
	rec := sendTradeJSON(t, tradeRouter(uc), http.MethodPost, "/api/portfolios/missing/trades/apply-cost", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

// One request for every book's banked P&L. The portfolio list needs it for each
// card, and asking per portfolio meant N requests just to fill in a footnote.
func TestTradeHandlerRealizedAnswersEveryBookAtOnce(t *testing.T) {
	banked, lost, total := 1234.5, -20.0, 1500.0
	uc := &fakeTradeUseCase{realized: []application.PortfolioRealized{
		{PortfolioID: "p1", RealizedPnL: &banked, TradeCount: 8, SkippedCodes: []string{"110022"}, TotalPnL: &total},
		{PortfolioID: "p2", RealizedPnL: &lost, TradeCount: 2},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/trades/realized", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body []struct {
		PortfolioID  string   `json:"portfolio_id"`
		RealizedPnL  *float64 `json:"realized_pnl"`
		TotalPnL     *float64 `json:"total_pnl"`
		TradeCount   int      `json:"trade_count"`
		SkippedCodes []string `json:"skipped_codes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if len(body) != 2 || body[0].PortfolioID != "p1" || body[0].RealizedPnL == nil || *body[0].RealizedPnL != 1234.5 || body[0].TradeCount != 8 {
		t.Fatalf("unexpected body: %+v", body)
	}
	// The combined figure travels with the banked one, so a card can show both
	// without a second request.
	if body[0].TotalPnL == nil || *body[0].TotalPnL != 1500 {
		t.Fatalf("total p&l did not survive the boundary: %+v", body[0])
	}
	if len(body[0].SkippedCodes) != 1 || body[0].SkippedCodes[0] != "110022" {
		t.Fatalf("the codes left out of the total have to travel with it: %+v", body[0])
	}
}

// An empty ledger answers an empty array, not null: the client maps over it.
func TestTradeHandlerRealizedAnswersAnArrayWhenThereIsNoLedger(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/trades/realized", nil)
	rec := httptest.NewRecorder()
	tradeRouter(&fakeTradeUseCase{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status=%d body=%q, want 200 []", rec.Code, rec.Body.String())
	}
}

// One download per portfolio was the only way to answer "what did I trade last
// year", and there was nothing to hand an accountant.
func TestTradeHandlerExportsEveryBookInOneFile(t *testing.T) {
	uc := &fakeTradeUseCase{exportRows: []application.TradeExportRow{
		{PortfolioName: "核心组合", Trade: domain.Trade{
			Code: "005827", Name: "易方达蓝筹", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000,
		}},
		{PortfolioName: "卫星组合", Trade: domain.Trade{
			Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-07-02", Amount: 600,
		}},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/trades/export", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	// The book column is what separates the stacked ledgers.
	if !strings.HasPrefix(strings.TrimPrefix(body, "\ufeff"), "portfolio,trade_date") {
		t.Fatalf("组合列必须在最前: %q", body)
	}
	for _, want := range []string{"核心组合", "卫星组合", "005827", "110022"} {
		if !strings.Contains(body, want) {
			t.Fatalf("export is missing %q:\n%s", want, body)
		}
	}
	// Excel assumes the system codepage without a BOM and garbles the names.
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatal("missing UTF-8 BOM")
	}
	if disposition := rec.Header().Get("Content-Disposition"); !strings.Contains(disposition, "trades-all.csv") {
		t.Fatalf("Content-Disposition = %q", disposition)
	}
}

// An unrecorded share count stays an empty cell in both exports: a 0 would
// round-trip back in as a real share count and drive the cost amortization.
func TestTradeHandlerAccountExportLeavesAnAbsentShareCountEmpty(t *testing.T) {
	uc := &fakeTradeUseCase{exportRows: []application.TradeExportRow{
		{PortfolioName: "核心组合", Trade: domain.Trade{
			Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000,
		}},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/trades/export", nil)
	rec := httptest.NewRecorder()
	tradeRouter(uc).ServeHTTP(rec, req)

	if strings.Contains(rec.Body.String(), ",0,") {
		t.Fatalf("an absent share count was written as 0:\n%s", rec.Body.String())
	}
}

// An empty ledger answers an empty array, not null: the client maps over it.
func TestTradeHandlerByCodeAnswersAnArrayWhenThereIsNoLedger(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/trades/by-code", nil)
	rec := httptest.NewRecorder()
	tradeRouter(&fakeTradeUseCase{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("body = %q, want []", body)
	}
}
