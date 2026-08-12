package marketdata

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// FundPortfolioProvider reads a fund's disclosed top holdings from EastMoney's
// F10 archive (fundf10 `type=jjcc`).
//
// The endpoint answers with a JS assignment whose `content` is an HTML table —
// there is no JSON mirror of it. Parsing HTML with regexes is normally a bad
// trade, but this table's shape is fixed by the page it feeds, and the columns
// are located by their header text rather than by position, so a column
// appearing or moving changes nothing.
type FundPortfolioProvider struct {
	client  *resty.Client
	baseURL string
}

type FundPortfolioArgs struct {
	Timeout time.Duration
}

func NewFundPortfolioProvider(args FundPortfolioArgs) FundPortfolioProvider {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	return FundPortfolioProvider{client: client, baseURL: "https://fundf10.eastmoney.com"}
}

// FundPortfolio returns the fund's most recent disclosed top holdings.
func (p FundPortfolioProvider) FundPortfolio(ctx context.Context, code string) (domain.FundPortfolio, error) {
	normalized := domain.NormalizeCode(code)
	url := fmt.Sprintf("%s/FundArchivesDatas.aspx?type=jjcc&code=%s&topline=10&year=&month=&rt=0",
		p.baseURL, normalized)
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		SetHeader("Referer", "https://fundf10.eastmoney.com/").
		Get(url)
	if err != nil {
		return domain.FundPortfolio{}, err
	}
	if resp.IsError() {
		return domain.FundPortfolio{}, fmt.Errorf("上游返回 %d", resp.StatusCode())
	}
	return ParseFundPortfolio(normalized, resp.String())
}

var (
	contentPattern    = regexp.MustCompile(`(?s)content:"(.*?)",\s*arryear:`)
	boxItemPattern    = regexp.MustCompile(`(?s)<div class='boxitem[^']*'>.*?</table>`)
	reportDatePattern = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})`)
	theadPattern      = regexp.MustCompile(`(?s)<thead>(.*?)</thead>`)
	tbodyPattern      = regexp.MustCompile(`(?s)<tbody>(.*?)</tbody>`)
	rowPattern        = regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	cellPattern       = regexp.MustCompile(`(?s)<t[dh][^>]*>(.*?)</t[dh]>`)
	tagPattern        = regexp.MustCompile(`<[^>]*>`)
)

// ParseFundPortfolio pulls the first (most recent) disclosure block out of the
// endpoint's response.
//
// Only the first block is read: the payload carries several quarters, and
// merging them would silently mix reporting periods into one weight column.
func ParseFundPortfolio(code, body string) (domain.FundPortfolio, error) {
	contentMatch := contentPattern.FindStringSubmatch(body)
	if contentMatch == nil {
		return domain.FundPortfolio{}, fmt.Errorf("上游未返回持仓数据")
	}
	content := contentMatch[1]

	block := boxItemPattern.FindString(content)
	if block == "" {
		return domain.FundPortfolio{}, fmt.Errorf("该基金未披露股票持仓")
	}

	portfolio := domain.FundPortfolio{FundCode: code}
	if date := reportDatePattern.FindString(block); date != "" {
		portfolio.ReportDate = date
	}

	headers := theadPattern.FindStringSubmatch(block)
	if headers == nil {
		return domain.FundPortfolio{}, fmt.Errorf("持仓表缺少表头，无法定位列")
	}
	columns := stripCells(headers[1])
	codeIdx := columnIndex(columns, "股票代码")
	nameIdx := columnIndex(columns, "股票名称")
	weightIdx := columnIndex(columns, "占净值")
	if codeIdx < 0 || nameIdx < 0 || weightIdx < 0 {
		return domain.FundPortfolio{}, fmt.Errorf("持仓表缺少代码/名称/占净值比例列")
	}

	rows := tbodyPattern.FindStringSubmatch(block)
	if rows == nil {
		return domain.FundPortfolio{}, fmt.Errorf("该基金未披露股票持仓")
	}
	for _, row := range rowPattern.FindAllStringSubmatch(rows[1], -1) {
		cells := stripCells(row[1])
		if len(cells) <= weightIdx || len(cells) <= codeIdx || len(cells) <= nameIdx {
			continue
		}
		stockCode := cells[codeIdx]
		if stockCode == "" {
			continue
		}
		weight, ok := parsePercent(cells[weightIdx])
		if !ok {
			continue
		}
		portfolio.Holdings = append(portfolio.Holdings, domain.FundHolding{
			StockCode: stockCode,
			// A trailing * marks a name that reached the listed company's top ten
			// circulating shareholders without reaching this fund's top ten. It is
			// a footnote about the disclosure, not part of the name.
			StockName: strings.TrimSuffix(cells[nameIdx], "*"),
			WeightPct: weight,
		})
	}
	if len(portfolio.Holdings) == 0 {
		return domain.FundPortfolio{}, fmt.Errorf("该基金未披露股票持仓")
	}
	if portfolio.ReportDate == "" {
		// Weights without a period cannot be aged, and an undated look-through
		// would quietly present a year-old disclosure as current.
		return domain.FundPortfolio{}, fmt.Errorf("持仓数据缺少报告期")
	}
	return portfolio, nil
}

func stripCells(fragment string) []string {
	matches := cellPattern.FindAllStringSubmatch(fragment, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		out = append(out, stripTags(match[1]))
	}
	return out
}

func stripTags(fragment string) string {
	text := tagPattern.ReplaceAllString(fragment, "")
	text = strings.ReplaceAll(text, "&nbsp;", " ")
	return strings.TrimSpace(text)
}

func columnIndex(columns []string, needle string) int {
	for i, column := range columns {
		if strings.Contains(column, needle) {
			return i
		}
	}
	return -1
}

func parsePercent(text string) (float64, bool) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "%"))
	if trimmed == "" || trimmed == "-" {
		return 0, false
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(trimmed, ",", ""), 64)
	if err != nil {
		return 0, false
	}
	return value, true
}
