package httpapi

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type TradeUseCase interface {
	Create(ctx context.Context, userID, portfolioID string, cmd application.TradeCommand) (string, error)
	List(ctx context.Context, userID, portfolioID string) (application.TradeLedgerView, error)
	Update(ctx context.Context, userID, id string, cmd application.TradeCommand) error
	Delete(ctx context.Context, userID, id string) error
	ApplyCostBasis(ctx context.Context, userID, portfolioID string) (application.CostBasisApplyResult, error)
	MarkToMarketPreview(ctx context.Context, userID, portfolioID string) (application.MarkToMarketView, error)
	ApplyMarkToMarket(ctx context.Context, userID, portfolioID string) (application.MarkToMarketResult, error)
	ImportCSV(ctx context.Context, userID, portfolioID, raw string, dryRun bool) (application.TradeImportResult, error)
	RealizedByPortfolio(ctx context.Context, userID string) ([]application.PortfolioRealized, error)
	ExportAll(ctx context.Context, userID string) ([]application.TradeExportRow, error)
	RealizedByCode(ctx context.Context, userID string) ([]application.CodeRealized, error)
}

type TradeHandler struct {
	trades TradeUseCase
}

func NewTradeHandler(t TradeUseCase) TradeHandler {
	return TradeHandler{trades: t}
}

// tradePayload mirrors domain.Trade's json tags. Shares stays a pointer all the
// way through the boundary: bound to a float64 it would arrive as 0 for an absent
// key, which is a real share count and would drive the cost amortization.
type tradePayload struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Side      string   `json:"side"`
	TradeDate string   `json:"trade_date"`
	Amount    float64  `json:"amount"`
	Shares    *float64 `json:"shares"`
	Fee       float64  `json:"fee"`
	Note      string   `json:"note"`
	// AllowDuplicate is the client answering 「yes, record it again」 after being
	// told the ledger already has this exact row. Absent means no, which is what
	// makes the second identical row a decision rather than an accident.
	AllowDuplicate bool `json:"allow_duplicate"`
}

func (p tradePayload) toCommand() application.TradeCommand {
	return application.TradeCommand{
		Code:      p.Code,
		Name:      p.Name,
		Side:      domain.TradeSide(p.Side),
		TradeDate: p.TradeDate,
		Amount:    p.Amount,
		Shares:    p.Shares,
		Fee:       p.Fee,
		Note:      p.Note,

		AllowDuplicate: p.AllowDuplicate,
	}
}

func (h TradeHandler) List(c *gin.Context) {
	view, err := h.trades.List(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// Realized answers every book's banked P&L in one request. Per-portfolio it would
// be one request per card, which is why the list showed no P&L at all.
func (h TradeHandler) Realized(c *gin.Context) {
	items, err := h.trades.RealizedByPortfolio(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	if items == nil {
		items = []application.PortfolioRealized{}
	}
	c.JSON(http.StatusOK, items)
}

func (h TradeHandler) Create(c *gin.Context) {
	var req tradePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	id, err := h.trades.Create(c.Request.Context(), currentUserID(c), c.Param("id"), req.toCommand())
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h TradeHandler) Update(c *gin.Context) {
	var req tradePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	if err := h.trades.Update(c.Request.Context(), currentUserID(c), c.Param("tradeId"), req.toCommand()); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h TradeHandler) Delete(c *gin.Context) {
	if err := h.trades.Delete(c.Request.Context(), currentUserID(c), c.Param("tradeId")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ExportCSV downloads the ledger as a file the importer can read straight back.
//
// It is deliberately the raw rows and not the derived basis: the basis is a pure
// function of the ledger, so exporting it would ship a second copy of the
// amortization rules that goes stale the moment a row is edited in Excel.
func (h TradeHandler) ExportCSV(c *gin.Context) {
	view, err := h.trades.List(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	var b strings.Builder
	// Excel assumes the system codepage without a BOM, which garbles the names.
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"trade_date", "side", "code", "name", "amount", "shares", "fee", "note"})
	// Oldest first. The API hands back newest-first for display, but the importer
	// replays the file in order and a same-day sale must amortize after its buy.
	trades := view.Trades
	for i := len(trades) - 1; i >= 0; i-- {
		_ = w.Write(tradeCSVCells(trades[i]))
	}
	w.Flush()
	c.Header("Content-Disposition", attachmentDisposition("trades-"+c.Param("id")+".csv"))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(b.String()))
}

// RealizedByCodeList answers what each code has done across the whole account.
//
// Account-wide rather than per portfolio: a code held in three books had three
// separate rows in three tabs and no total anywhere.
func (h TradeHandler) RealizedByCodeList(c *gin.Context) {
	rows, err := h.trades.RealizedByCode(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	if rows == nil {
		rows = []application.CodeRealized{}
	}
	c.JSON(http.StatusOK, rows)
}

// ExportAllCSV downloads every book's ledger as one file.
//
// One download per portfolio was the only way to answer "what did I trade last
// year", and there was nothing to hand an accountant. The 组合 column is what
// separates the stacked ledgers — and the importer refuses a file naming two
// books, so splitting it back up cannot silently merge them.
func (h TradeHandler) ExportAllCSV(c *gin.Context) {
	rows, err := h.trades.ExportAll(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	var b strings.Builder
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"portfolio", "trade_date", "side", "code", "name", "amount", "shares", "fee", "note"})
	for _, row := range rows {
		cells := tradeCSVCells(row.Trade)
		_ = w.Write(append([]string{csvSafeCell(row.PortfolioName)}, cells...))
	}
	w.Flush()
	c.Header("Content-Disposition", attachmentDisposition("trades-all.csv"))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(b.String()))
}

// tradeCSVCells is one ledger row's cells, shared by both exports so the two
// files cannot drift into different column meanings.
func tradeCSVCells(t domain.Trade) []string {
	shares := ""
	// An unrecorded share count stays an empty cell. Writing 0 would round-trip
	// back in as a real share count and divide the cost amortization by it.
	if t.Shares != nil {
		shares = strconv.FormatFloat(*t.Shares, 'f', -1, 64)
	}
	fee := ""
	if t.Fee != 0 {
		fee = strconv.FormatFloat(t.Fee, 'f', -1, 64)
	}
	return []string{
		t.TradeDate,
		string(t.Side),
		csvSafeCell(t.Code),
		csvSafeCell(t.Name),
		strconv.FormatFloat(t.Amount, 'f', -1, 64),
		shares,
		fee,
		csvSafeCell(t.Note),
	}
}

// ImportCSV replays a CSV file into the ledger.
//
// The file arrives as a JSON string rather than a multipart upload because the
// browser has to read it anyway to offer the dry run, and one shape for both
// calls means the preview and the commit cannot disagree about what was parsed.
//
// A file with bad rows answers 400 carrying the same result body as a success,
// so the UI shows the offending line numbers instead of one flat message.
func (h TradeHandler) ImportCSV(c *gin.Context) {
	var req struct {
		CSV    string `json:"csv"`
		DryRun bool   `json:"dry_run"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	result, err := h.trades.ImportCSV(c.Request.Context(), currentUserID(c), c.Param("id"), req.CSV, req.DryRun)
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	if result.ErrorCount > 0 {
		c.JSON(http.StatusBadRequest, result)
		return
	}
	c.JSON(http.StatusOK, result)
}

// ApplyCostBasis is a POST rather than part of the ledger read because it rewrites
// the portfolio's holdings. The response says exactly what it touched, which the
// UI shows instead of a bare "已完成".
// MarkToMarketPreview reports what each holding would be worth at current prices.
//
// A GET because it writes nothing: this replaces numbers the user typed in, so they
// see the before and after — and what could not be priced — before agreeing to it.
func (h TradeHandler) MarkToMarketPreview(c *gin.Context) {
	view, err := h.trades.MarkToMarketPreview(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// ApplyMarkToMarket writes those values onto the holdings.
func (h TradeHandler) ApplyMarkToMarket(c *gin.Context) {
	result, err := h.trades.ApplyMarkToMarket(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h TradeHandler) ApplyCostBasis(c *gin.Context) {
	result, err := h.trades.ApplyCostBasis(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
