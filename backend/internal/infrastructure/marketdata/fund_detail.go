package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"
)

// netValueTrendWindow caps how many recent daily net-value points we attach.
// Enough to convey the recent curve to the AI without bloating the prompt.
const netValueTrendWindow = 30

// EastMoney pingzhongdata exposes a fund's trailing returns as JS string
// literals. The suffixes are EastMoney's own convention:
//
//	syl_1y -> 近1月 (1 month)   syl_3y -> 近3月 (3 months)
//	syl_6y -> 近6月 (6 months)  syl_1n -> 近1年 (1 year)
var (
	sylReturn1M = regexp.MustCompile(`var\s+syl_1y\s*=\s*"([^"]*)"`)
	sylReturn3M = regexp.MustCompile(`var\s+syl_3y\s*=\s*"([^"]*)"`)
	sylReturn6M = regexp.MustCompile(`var\s+syl_6y\s*=\s*"([^"]*)"`)
	sylReturn1Y = regexp.MustCompile(`var\s+syl_1n\s*=\s*"([^"]*)"`)
	fundName    = regexp.MustCompile(`var\s+fS_name\s*=\s*"([^"]*)"`)
)

// chinaTZ formats EastMoney's epoch-ms timestamps into the calendar day they
// represent in Beijing time (the exchange/fund timezone).
var chinaTZ = time.FixedZone("CST", 8*3600)

// fundDetail is the merged, structured result of parsing one pingzhongdata feed.
type fundDetail struct {
	Name        string
	Performance *domain.FundPerformance
	Profile     *domain.FundProfile
}

// fetchFundDetail retrieves and parses EastMoney's pingzhongdata feed for a
// 6-digit CN fund: trailing returns, net-value curve, peer ranking, scale,
// asset allocation and manager. Best-effort: any failure returns a zero
// fundDetail so the caller can keep the base quote.
func (p Provider) fetchFundDetail(ctx context.Context, code string) (fundDetail, error) {
	body, err := p.fetchPingzhongdata(ctx, code)
	if err != nil {
		return fundDetail{}, err
	}
	return parseFundDetail(body), nil
}

// fetchPingzhongdata retrieves the raw feed. Shared with FundNavHistory, which
// reads the same document for a different slice of it.
func (p Provider) fetchPingzhongdata(ctx context.Context, code string) (string, error) {
	url := fmt.Sprintf("%s/pingzhongdata/%s.js", p.endpoints.fundDetail, code)
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		Get(url)
	if err != nil {
		return "", fmt.Errorf("EastMoney pingzhongdata request failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return "", fmt.Errorf("EastMoney pingzhongdata returned status %d", resp.StatusCode())
	}
	return string(resp.Body()), nil
}

func parseFundDetail(body string) fundDetail {
	detail := fundDetail{
		Performance: parseFundPerformance(body),
	}
	if m := fundName.FindStringSubmatch(body); len(m) == 2 {
		detail.Name = m[1]
	}

	profile := &domain.FundProfile{}
	parseManager(body, profile)
	parsePeerRank(body, profile)
	parseScale(body, profile)
	parseAssetAllocation(body, profile)
	parseNetValueTrend(body, profile)

	if !profileEmpty(profile) {
		detail.Profile = profile
	}
	return detail
}

func parseFundPerformance(body string) *domain.FundPerformance {
	r1m, ok1m := matchPercent(sylReturn1M, body)
	r3m, ok3m := matchPercent(sylReturn3M, body)
	r6m, ok6m := matchPercent(sylReturn6M, body)
	r1y, ok1y := matchPercent(sylReturn1Y, body)
	if !ok1m && !ok3m && !ok6m && !ok1y {
		return nil
	}
	return &domain.FundPerformance{
		Return1M: r1m,
		Return3M: r3m,
		Return6M: r6m,
		Return1Y: r1y,
	}
}

func parseManager(body string, profile *domain.FundProfile) {
	var managers []struct {
		Name     string `json:"name"`
		Star     int    `json:"star"`
		WorkTime string `json:"workTime"`
	}
	if !unmarshalVar(body, "Data_currentFundManager", &managers) || len(managers) == 0 {
		return
	}
	profile.Manager = strings.TrimSpace(managers[0].Name)
	profile.ManagerTenure = strings.TrimSpace(managers[0].WorkTime)
	profile.ManagerStar = managers[0].Star
}

func parsePeerRank(body string, profile *domain.FundProfile) {
	var points []struct {
		X  int64  `json:"x"`
		Y  int    `json:"y"`
		Sc string `json:"sc"`
	}
	if !unmarshalVar(body, "Data_rateInSimilarType", &points) || len(points) == 0 {
		return
	}
	latest := points[len(points)-1]
	profile.RankInCategory = latest.Y
	if total, err := strconv.Atoi(latest.Sc); err == nil {
		profile.CategoryTotal = total
	}
	profile.RankDate = formatEpochMillis(latest.X)
}

func parseScale(body string, profile *domain.FundProfile) {
	var scale struct {
		Categories []string `json:"categories"`
		Series     []struct {
			Y float64 `json:"y"`
		} `json:"series"`
	}
	if !unmarshalVar(body, "Data_fluctuationScale", &scale) || len(scale.Series) == 0 {
		return
	}
	profile.ScaleYi = scale.Series[len(scale.Series)-1].Y
	if len(scale.Categories) > 0 {
		profile.ScaleDate = scale.Categories[len(scale.Categories)-1]
	}
}

func parseAssetAllocation(body string, profile *domain.FundProfile) {
	var alloc struct {
		Categories []string `json:"categories"`
		Series     []struct {
			Name string    `json:"name"`
			Data []float64 `json:"data"`
		} `json:"series"`
	}
	if !unmarshalVar(body, "Data_assetAllocation", &alloc) || len(alloc.Categories) == 0 {
		return
	}
	last := len(alloc.Categories) - 1
	result := &domain.FundAssetAllocation{Date: alloc.Categories[last]}
	found := false
	for _, series := range alloc.Series {
		if last >= len(series.Data) {
			continue
		}
		value := series.Data[last]
		switch {
		case strings.HasPrefix(series.Name, "股票"):
			result.StockPct = value
			found = true
		case strings.HasPrefix(series.Name, "债券"):
			result.BondPct = value
			found = true
		case strings.HasPrefix(series.Name, "现金"):
			result.CashPct = value
			found = true
		}
	}
	if found {
		profile.AssetAllocation = result
	}
}

func parseNetValueTrend(body string, profile *domain.FundProfile) {
	var points []struct {
		X int64   `json:"x"`
		Y float64 `json:"y"`
	}
	if !unmarshalVar(body, "Data_netWorthTrend", &points) || len(points) == 0 {
		return
	}
	if len(points) > netValueTrendWindow {
		points = points[len(points)-netValueTrendWindow:]
	}
	trend := make([]domain.FundNetValuePoint, 0, len(points))
	for _, point := range points {
		trend = append(trend, domain.FundNetValuePoint{
			Date:     formatEpochMillis(point.X),
			NetValue: point.Y,
		})
	}
	profile.NetValueTrend = trend
}

func profileEmpty(profile *domain.FundProfile) bool {
	return profile.Manager == "" &&
		profile.RankInCategory == 0 &&
		profile.ScaleYi == 0 &&
		profile.AssetAllocation == nil &&
		len(profile.NetValueTrend) == 0
}

func matchPercent(re *regexp.Regexp, body string) (float64, bool) {
	m := re.FindStringSubmatch(body)
	if len(m) != 2 || m[1] == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func formatEpochMillis(ms int64) string {
	return time.UnixMilli(ms).In(chinaTZ).Format("2006-01-02")
}

// unmarshalVar locates `var <name> = <json>` in a pingzhongdata body, extracts
// the JSON array/object via a balanced, string-aware bracket scan, and
// unmarshals it into target. Returns false when the var is absent or invalid.
func unmarshalVar(body, name string, target any) bool {
	raw, ok := extractJSONValue(body, name)
	if !ok {
		return false
	}
	return json.Unmarshal([]byte(raw), target) == nil
}

func extractJSONValue(body, name string) (string, bool) {
	marker := "var " + name
	idx := strings.Index(body, marker)
	if idx < 0 {
		return "", false
	}
	rest := body[idx+len(marker):]
	start := strings.IndexAny(rest, "[{")
	if start < 0 {
		return "", false
	}
	rest = rest[start:]

	depth := 0
	inString := false
	escaped := false
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				return rest[:i+1], true
			}
		}
	}
	return "", false
}
