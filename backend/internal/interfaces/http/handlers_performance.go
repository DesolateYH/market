package httpapi

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type PerformanceUseCase interface {
	Series(ctx context.Context, userID, portfolioID, rng, benchmarkCode string) (application.Performance, error)
}

// PerformancePortfolios confirms the portfolio exists and belongs to the caller
// (repository.PortfolioRepository). The series itself is built from completed
// runs, of which a missing portfolio has none — indistinguishable from a real
// portfolio nobody has analysed yet.
type PerformancePortfolios interface {
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
}

type PerformanceHandler struct {
	perf       PerformanceUseCase
	portfolios PerformancePortfolios
}

func NewPerformanceHandler(p PerformanceUseCase, portfolios PerformancePortfolios) PerformanceHandler {
	return PerformanceHandler{perf: p, portfolios: portfolios}
}

// portfolioExists writes the 404 (or 500) itself and reports false when the
// caller should stop. A portfolio-scoped read on a deleted — or another
// account's — id must not come back as an empty list, which reads as "nothing
// here yet" and hides a stale link. A nil reader skips the check.
func portfolioExists(c *gin.Context, portfolios PerformancePortfolios) bool {
	if portfolios == nil {
		return true
	}
	if _, err := portfolios.Get(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
			return false
		}
		writeInternalError(c, err)
		return false
	}
	return true
}

func (h PerformanceHandler) Get(c *gin.Context) {
	if !portfolioExists(c, h.portfolios) {
		return
	}
	rng := c.Query("range")
	if rng == "" {
		rng = "all"
	}
	perf, err := h.perf.Series(c.Request.Context(), currentUserID(c), c.Param("id"), rng, c.Query("benchmark"))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, perf)
}

// ExportCSV downloads the whole series as one file. The API returns it as JSON
// for the charts, but somebody who wants to do their own arithmetic on three
// years of daily values had no way to get them out.
func (h PerformanceHandler) ExportCSV(c *gin.Context) {
	if !portfolioExists(c, h.portfolios) {
		return
	}
	rng := c.Query("range")
	if rng == "" {
		rng = "all"
	}
	perf, err := h.perf.Series(c.Request.Context(), currentUserID(c), c.Param("id"), rng, c.Query("benchmark"))
	if err != nil {
		writeInternalError(c, err)
		return
	}

	benchByTime := map[time.Time]*float64{}
	if perf.Benchmark != nil {
		for _, p := range perf.Benchmark.Points {
			benchByTime[p.T] = p.ReturnPct
		}
	}

	var b strings.Builder
	// Excel assumes the system codepage without a BOM, which garbles Chinese.
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	header := []string{"date", "value", "cumulative_return_pct", "drawdown_pct"}
	if perf.Benchmark != nil {
		header = append(header, "benchmark_return_pct")
	}
	_ = w.Write(header)
	for _, p := range perf.Points {
		row := []string{
			// The trading day in market time, so the file lines up with what the
			// chart showed rather than shifting by a day in a western zone.
			p.T.In(marketZone()).Format("2006-01-02"),
			money(p.Value),
			percent(p.CumulativeReturnPct),
			percent(p.DrawdownPct),
		}
		if perf.Benchmark != nil {
			// Blank where the index history does not reach: a 0 would read as the
			// index having been flat that day.
			cell := ""
			if v := benchByTime[p.T]; v != nil {
				cell = percent(*v)
			}
			row = append(row, cell)
		}
		_ = w.Write(row)
	}
	w.Flush()

	c.Header("Content-Disposition", attachmentDisposition("performance-"+c.Param("id")+".csv"))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(b.String()))
}

// The chained return index accumulates float64 error, so its shortest
// round-trip form is things like "1.0000000000000009". Fixed decimals keep the
// file readable in a spreadsheet without losing anything meaningful: four
// decimals on a percent is a hundredth of a basis point, two on money is a cent.
func percent(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
func money(v float64) string   { return strconv.FormatFloat(v, 'f', 2, 64) }

// marketZone is the exchange calendar the dates are labelled in.
func marketZone() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*60*60)
}

// ListBenchmarks tells the client which indices it may ask for, so the choices
// stay in one place instead of being duplicated in the UI.
func (h PerformanceHandler) ListBenchmarks(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"benchmarks": domain.Benchmarks()})
}
