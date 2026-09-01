package httpapi

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type PortfolioManagementUseCase interface {
	Create(ctx context.Context, userID string, cmd application.CreatePortfolioCommand) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
	Update(ctx context.Context, userID, id string, cmd application.UpdatePortfolioCommand) error
	AddHolding(ctx context.Context, userID, portfolioID string, holding domain.Holding) error
	Delete(ctx context.Context, userID, id string) error
	SetArchived(ctx context.Context, userID, id string, archived bool) error
}

// AnalysisUseCase triggers a persisted analysis run.
type AnalysisUseCase interface {
	RunAndPersist(ctx context.Context, userID, portfolioID string, trigger domain.TriggeredBy, onProgress ...func(domain.AnalysisProgress)) (string, error)
}

// AnalysisHistoryReader reads persisted runs.
type AnalysisHistoryReader interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]repository.RunSummary, error)
	ListQuick(ctx context.Context, userID string, limit int) ([]repository.RunSummary, error)
	Get(ctx context.Context, userID, id string) (domain.AnalysisRun, error)
	Delete(ctx context.Context, userID, id string) error
}

type PortfolioHandler struct {
	portfolios PortfolioManagementUseCase
	analysis   AnalysisUseCase
	history    AnalysisHistoryReader
}

func NewPortfolioHandler(p PortfolioManagementUseCase, a AnalysisUseCase, h AnalysisHistoryReader) PortfolioHandler {
	return PortfolioHandler{portfolios: p, analysis: a, history: h}
}

type holdingPayload struct {
	Code string `json:"code"`
	// The 中文名 input and both importers send this. The server only fills in
	// names it can resolve, so dropping it loses anything the resolver doesn't
	// know — and since 复制组合 / 加入组合 resend the whole book, dropping it
	// also erases names that were already stored.
	Name          string  `json:"name,omitempty"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}

type portfolioPayload struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	CashAmount  float64          `json:"cash_amount"`
	RiskProfile string           `json:"risk_profile"`
	Holdings    []holdingPayload `json:"holdings"`
}

func toDomainHoldings(in []holdingPayload) []domain.Holding {
	out := make([]domain.Holding, 0, len(in))
	for _, h := range in {
		out = append(out, domain.Holding{
			Code:          h.Code,
			Name:          h.Name,
			Amount:        h.Amount,
			CostAmount:    h.CostAmount,
			YesterdayGain: h.YesterdayGain,
			HoldingGain:   h.HoldingGain,
		})
	}
	return out
}

// portfolioListHolding is the slim holding shape the list needs: enough for the
// client to price the book (day P&L) without pulling every portfolio detail.
type portfolioListHolding struct {
	Code   string  `json:"code"`
	Name   string  `json:"name,omitempty"`
	Amount float64 `json:"amount"`
}

type portfolioListItem struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	CashAmount     float64                `json:"cash_amount"`
	RiskProfile    string                 `json:"risk_profile"`
	HoldingsCount  int                    `json:"holdings_count"`
	InvestedAmount float64                `json:"invested_amount"`
	Holdings       []portfolioListHolding `json:"holdings"`
	CreatedAt      int64                  `json:"created_at"`
	UpdatedAt      int64                  `json:"updated_at"`
	// ArchivedAt travels even though this is a trimmed projection: it is the only
	// thing that tells the list a book is retired, and everything the browser
	// does about archiving reads it from here — the 显示已归档 toggle, the dimmed
	// card, the account-wide holdings total that leaves those books out, and the
	// set of books the assistant may write to. Left out, the archive kept working
	// server-side while every one of those quietly behaved as if nothing had been
	// retired.
	//
	// A time, not a Unix second like the two above, because the detail endpoint
	// marshals domain.Portfolio directly and the browser reads both through the
	// same type.
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
}

func (h PortfolioHandler) List(c *gin.Context) {
	uid := currentUserID(c)
	items, err := h.portfolios.List(c.Request.Context(), uid)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	out := make([]portfolioListItem, 0, len(items))
	for _, p := range items {
		var invested float64
		holdings := make([]portfolioListHolding, 0, len(p.Holdings))
		for _, h := range p.Holdings {
			invested += h.Amount
			holdings = append(holdings, portfolioListHolding{Code: h.Code, Name: h.Name, Amount: h.Amount})
		}
		out = append(out, portfolioListItem{
			ID: p.ID, Name: p.Name, Description: p.Description,
			CashAmount: p.CashAmount, RiskProfile: string(p.RiskProfile.Normalized()),
			HoldingsCount: len(p.Holdings), InvestedAmount: invested, Holdings: holdings,
			CreatedAt: p.CreatedAt.Unix(), UpdatedAt: p.UpdatedAt.Unix(),
			ArchivedAt: p.ArchivedAt,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h PortfolioHandler) Create(c *gin.Context) {
	var req portfolioPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	id, err := h.portfolios.Create(c.Request.Context(), currentUserID(c), application.CreatePortfolioCommand{
		Name: req.Name, Description: req.Description, CashAmount: req.CashAmount,
		RiskProfile: domain.RiskProfile(req.RiskProfile), Holdings: toDomainHoldings(req.Holdings),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h PortfolioHandler) Get(c *gin.Context) {
	p, err := h.portfolios.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h PortfolioHandler) Update(c *gin.Context) {
	var req portfolioPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	err := h.portfolios.Update(c.Request.Context(), currentUserID(c), c.Param("id"), application.UpdatePortfolioCommand{
		Name: req.Name, Description: req.Description, CashAmount: req.CashAmount,
		RiskProfile: domain.RiskProfile(req.RiskProfile), Holdings: toDomainHoldings(req.Holdings),
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

// AddHolding appends one position. Separate from Update so a caller with one
// holding in hand (the watchlist's 加入组合) does not have to read the whole
// portfolio, splice its list, and write it all back.
func (h PortfolioHandler) AddHolding(c *gin.Context) {
	var req holdingPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	err := h.portfolios.AddHolding(c.Request.Context(), currentUserID(c), c.Param("id"), domain.Holding{
		Code: req.Code, Name: req.Name, Amount: req.Amount,
		CostAmount: req.CostAmount, YesterdayGain: req.YesterdayGain, HoldingGain: req.HoldingGain,
	})
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusCreated)
}

// Export downloads the portfolio's holdings as an attachment.
// ?format=csv returns BOM-prefixed code,name,amount,cost_amount,holding_gain,
// weight_pct rows; default is the portfolio JSON (round-trippable back into
// PUT /portfolios/:id).
func (h PortfolioHandler) Export(c *gin.Context) {
	p, err := h.portfolios.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	if c.Query("format") == "csv" {
		var total float64
		for _, hd := range p.Holdings {
			total += hd.Amount
		}
		var b strings.Builder
		// Excel assumes the system codepage unless the file starts with a BOM,
		// which turns Chinese names into mojibake on open.
		b.WriteString("\ufeff")
		w := csv.NewWriter(&b)
		_ = w.Write([]string{"code", "name", "amount", "cost_amount", "holding_gain", "weight_pct"})
		for _, hd := range p.Holdings {
			weight := 0.0
			if total > 0 {
				weight = hd.Amount / total * 100
			}
			_ = w.Write([]string{
				csvSafeCell(hd.Code),
				csvSafeCell(hd.Name),
				strconv.FormatFloat(hd.Amount, 'f', -1, 64),
				strconv.FormatFloat(hd.CostAmount, 'f', -1, 64),
				strconv.FormatFloat(hd.HoldingGain, 'f', -1, 64),
				strconv.FormatFloat(weight, 'f', 2, 64),
			})
		}
		w.Flush()
		c.Header("Content-Disposition", attachmentDisposition(p.Name+".csv"))
		c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(b.String()))
		return
	}
	c.Header("Content-Disposition", attachmentDisposition(p.Name+".json"))
	c.JSON(http.StatusOK, p)
}

// attachmentDisposition builds a Content-Disposition value with both an ASCII
// fallback filename and an RFC 5987 filename* (UTF-8 percent-encoded), so
// non-ASCII names like Chinese portfolio names download intact instead of being
// dropped or garbled by clients.
func attachmentDisposition(filename string) string {
	ascii := make([]rune, 0, len(filename))
	for _, r := range filename {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			ascii = append(ascii, '_')
		} else {
			ascii = append(ascii, r)
		}
	}
	fallback := string(ascii)
	if fallback == "" {
		fallback = "download"
	}
	return fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", fallback, url.PathEscape(filename))
}

// csvSafeCell neutralizes spreadsheet formula injection: a cell beginning with
// =, +, -, @ or a control char is executed as a formula when the file is
// reopened in Excel/Sheets, so prefix it with an apostrophe. Quoting/escaping
// of commas, quotes and newlines is handled by encoding/csv.
func csvSafeCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func (h PortfolioHandler) Delete(c *gin.Context) {
	if err := h.portfolios.Delete(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// SetArchived retires a book or brings it back.
//
// One route with the state in the body rather than /archive + /unarchive: the two
// directions are one column write, and splitting them into two endpoints is how
// they end up able to disagree.
func (h PortfolioHandler) SetArchived(c *gin.Context) {
	var req struct {
		Archived *bool `json:"archived"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return
	}
	// A pointer, so an absent key is refused rather than silently un-archiving.
	if req.Archived == nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "请提供 archived 字段（true 归档 / false 取消归档）")
		return
	}
	if err := h.portfolios.SetArchived(c.Request.Context(), currentUserID(c), c.Param("id"), *req.Archived); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h PortfolioHandler) Analyze(c *gin.Context) {
	runID, err := h.analysis.RunAndPersist(c.Request.Context(), currentUserID(c), c.Param("id"), domain.TriggeredByManual)
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run_id": runID})
}

func (h PortfolioHandler) ListRuns(c *gin.Context) {
	if !portfolioExists(c, h.portfolios) {
		return
	}
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.history.ListByPortfolio(c.Request.Context(), currentUserID(c), c.Param("id"), limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

// ListQuickRuns returns the user's portfolio-less (quick) analyses. They are
// archived like any run but, without a portfolio to hang off, had no way back
// into the UI once the page was left.
func (h PortfolioHandler) ListQuickRuns(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 20)
	runs, err := h.history.ListQuick(c.Request.Context(), currentUserID(c), limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func (h PortfolioHandler) GetRun(c *gin.Context) {
	run, err := h.history.Get(c.Request.Context(), currentUserID(c), c.Param("runId"))
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h PortfolioHandler) DeleteRun(c *gin.Context) {
	if err := h.history.Delete(c.Request.Context(), currentUserID(c), c.Param("runId")); err != nil {
		writePortfolioError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// writePortfolioError maps not-found sentinels to 404, validation to 400, else 500.
func writePortfolioError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound),
		errors.Is(err, application.ErrPortfolioNotFound),
		errors.Is(err, application.ErrWatchlistNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, application.ErrHoldingExists),
		// A question, not a rule: the client re-sends with allow_duplicate once the
		// user says they meant it.
		errors.Is(err, application.ErrDuplicateTrade):
		writeError(c, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrInvalidHolding),
		errors.Is(err, domain.ErrInvalidPortfolio),
		errors.Is(err, domain.ErrInvalidWatchlist),
		errors.Is(err, domain.ErrInvalidTrade),
		errors.Is(err, domain.ErrInvalidTradeCSV):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}

func parseLimit(raw string, def int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	const maxLimit = 1000
	if n > maxLimit {
		return maxLimit
	}
	return n
}
