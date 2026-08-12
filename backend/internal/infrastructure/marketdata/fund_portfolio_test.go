package marketdata

import (
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// The fixture is a verbatim capture of the endpoint. Pinning the parser against
// the real payload is the only way to notice EastMoney reshaping the table —
// a hand-written sample would keep passing after the page changed.
func TestParseFundPortfolioReadsTheRealPayload(t *testing.T) {
	body, err := os.ReadFile("testdata/jjcc_110022.txt")
	if err != nil {
		t.Fatalf("读取样本失败: %v", err)
	}

	portfolio, err := ParseFundPortfolio("110022", string(body))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if portfolio.ReportDate != "2026-06-30" {
		t.Fatalf("报告期期望 2026-06-30，得到 %q", portfolio.ReportDate)
	}
	if len(portfolio.Holdings) != 10 {
		t.Fatalf("期望 10 条重仓，得到 %d", len(portfolio.Holdings))
	}
	first := portfolio.Holdings[0]
	if first.StockCode != "600519" || first.StockName != "贵州茅台" {
		t.Fatalf("首行期望 600519 贵州茅台，得到 %s %s", first.StockCode, first.StockName)
	}
	if math.Abs(first.WeightPct-9.77) > 0.001 {
		t.Fatalf("首行占净值比例期望 9.77，得到 %.4f", first.WeightPct)
	}
	if portfolio.CoveragePct() <= 0 || portfolio.CoveragePct() > 100 {
		t.Fatalf("覆盖率应落在 0-100 之间，得到 %.2f", portfolio.CoveragePct())
	}
}

// Only the most recent quarter is read. The payload carries several, and
// concatenating them would mix reporting periods into one weight column while
// still looking like a single valid disclosure.
func TestParseFundPortfolioTakesOnlyTheMostRecentQuarter(t *testing.T) {
	body, err := os.ReadFile("testdata/jjcc_110022.txt")
	if err != nil {
		t.Fatalf("读取样本失败: %v", err)
	}
	if strings.Count(string(body), "boxitem") < 2 {
		t.Skip("样本只有一个报告期，这条断言无从检验")
	}
	portfolio, err := ParseFundPortfolio("110022", string(body))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(portfolio.Holdings) > 10 {
		t.Fatalf("多个报告期被合并了：得到 %d 条", len(portfolio.Holdings))
	}
}

// Columns are located by header text. A payload whose columns moved must still
// parse; one whose columns are gone must fail loudly rather than return
// whatever sat at the old index.
func TestParseFundPortfolioLocatesColumnsByHeader(t *testing.T) {
	shuffled := `var apidata={ content:"<div class='boxitem w790'><h4 class='t'>截止至：<font class='px12'>2026-03-31</font></h4>` +
		`<table class='w782 comm tzxq'><thead><tr><th>序号</th><th>占净值<br />比例</th><th>股票名称</th><th>股票代码</th></tr></thead>` +
		`<tbody><tr><td>1</td><td class='tor'>5.50%</td><td class='tol'><a href='#'>宁德时代</a></td><td><a href='#'>300750</a></td></tr></tbody>` +
		`</table></div>",arryear:[2026],curyear:2026};`

	portfolio, err := ParseFundPortfolio("000001", shuffled)
	if err != nil {
		t.Fatalf("列顺序变化后仍应能解析: %v", err)
	}
	if len(portfolio.Holdings) != 1 {
		t.Fatalf("期望 1 条，得到 %d", len(portfolio.Holdings))
	}
	if portfolio.Holdings[0].StockCode != "300750" || portfolio.Holdings[0].StockName != "宁德时代" {
		t.Fatalf("列错位了：%+v", portfolio.Holdings[0])
	}
	if math.Abs(portfolio.Holdings[0].WeightPct-5.5) > 0.001 {
		t.Fatalf("占净值比例期望 5.5，得到 %.4f", portfolio.Holdings[0].WeightPct)
	}
}

func TestParseFundPortfolioRejectsAMissingWeightColumn(t *testing.T) {
	noWeight := `var apidata={ content:"<div class='boxitem w790'><h4>截止至：<font>2026-03-31</font></h4>` +
		`<table><thead><tr><th>序号</th><th>股票代码</th><th>股票名称</th></tr></thead>` +
		`<tbody><tr><td>1</td><td>300750</td><td>宁德时代</td></tr></tbody></table></div>",arryear:[2026],curyear:2026};`

	if _, err := ParseFundPortfolio("000001", noWeight); err == nil {
		t.Fatal("缺少占净值比例列时应报错，而不是返回一份权重全为 0 的持仓")
	}
}

// A disclosure with no period cannot be aged, so the staleness rule would never
// fire and a year-old snapshot would read as current.
func TestParseFundPortfolioRejectsAMissingReportDate(t *testing.T) {
	noDate := `var apidata={ content:"<div class='boxitem w790'><h4>股票投资明细</h4>` +
		`<table><thead><tr><th>股票代码</th><th>股票名称</th><th>占净值比例</th></tr></thead>` +
		`<tbody><tr><td>300750</td><td>宁德时代</td><td>5.50%</td></tr></tbody></table></div>",arryear:[2026],curyear:2026};`

	if _, err := ParseFundPortfolio("000001", noDate); err == nil {
		t.Fatal("缺少报告期时应报错")
	}
}

func TestParseFundPortfolioRejectsAnEmptyBody(t *testing.T) {
	if _, err := ParseFundPortfolio("000001", "var apidata="); err == nil {
		t.Fatal("空响应应报错")
	}
}

func TestParseFundPortfolioStripsTheTopTenShareholderMarker(t *testing.T) {
	marked := `var apidata={ content:"<div class='boxitem w790'><h4>截止至：<font>2026-03-31</font></h4>` +
		`<table><thead><tr><th>股票代码</th><th>股票名称</th><th>占净值比例</th></tr></thead>` +
		`<tbody><tr><td>300750</td><td>宁德时代*</td><td>5.50%</td></tr></tbody></table></div>",arryear:[2026],curyear:2026};`

	portfolio, err := ParseFundPortfolio("000001", marked)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if portfolio.Holdings[0].StockName != "宁德时代" {
		t.Fatalf("* 是披露口径的脚注而不是名字的一部分，得到 %q", portfolio.Holdings[0].StockName)
	}
}

type stubFundPortfolioSource struct {
	mu     sync.Mutex
	calls  map[string]int
	fail   map[string]error
	peak   int64
	inHand int64
	delay  time.Duration
}

func newStubSource() *stubFundPortfolioSource {
	return &stubFundPortfolioSource{calls: map[string]int{}, fail: map[string]error{}}
}

func (s *stubFundPortfolioSource) FundPortfolio(ctx context.Context, code string) (domain.FundPortfolio, error) {
	current := atomic.AddInt64(&s.inHand, 1)
	for {
		peak := atomic.LoadInt64(&s.peak)
		if current <= peak || atomic.CompareAndSwapInt64(&s.peak, peak, current) {
			break
		}
	}
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	atomic.AddInt64(&s.inHand, -1)

	s.mu.Lock()
	s.calls[code]++
	err := s.fail[code]
	s.mu.Unlock()
	if err != nil {
		return domain.FundPortfolio{}, err
	}
	return domain.FundPortfolio{
		FundCode:   code,
		ReportDate: "2026-06-30",
		Holdings:   []domain.FundHolding{{StockCode: "600519", StockName: "贵州茅台", WeightPct: 9.5}},
	}, nil
}

func TestCachingFundPortfolioServesTheSecondCallFromCache(t *testing.T) {
	stub := newStubSource()
	cache := NewCachingFundPortfolio(stub, time.Hour)

	for i := 0; i < 3; i++ {
		if _, err := cache.FundPortfolio(context.Background(), "110022"); err != nil {
			t.Fatalf("第 %d 次取数失败: %v", i+1, err)
		}
	}
	if stub.calls["110022"] != 1 {
		t.Fatalf("期望只打一次上游，实际 %d 次", stub.calls["110022"])
	}
}

// A fund that was briefly unreachable must get a fresh chance on the next
// request; caching the failure would hide it for the whole TTL — a week.
func TestCachingFundPortfolioNeverCachesAFailure(t *testing.T) {
	stub := newStubSource()
	stub.fail["110022"] = errors.New("上游超时")
	cache := NewCachingFundPortfolio(stub, time.Hour)

	if _, err := cache.FundPortfolio(context.Background(), "110022"); err == nil {
		t.Fatal("期望第一次失败")
	}
	stub.mu.Lock()
	delete(stub.fail, "110022")
	stub.mu.Unlock()

	if _, err := cache.FundPortfolio(context.Background(), "110022"); err != nil {
		t.Fatalf("恢复后第二次应成功，得到 %v", err)
	}
	if stub.calls["110022"] != 2 {
		t.Fatalf("失败不应进缓存，期望打两次上游，实际 %d 次", stub.calls["110022"])
	}
}

func TestCachingFundPortfolioHandsOutCopies(t *testing.T) {
	cache := NewCachingFundPortfolio(newStubSource(), time.Hour)
	first, err := cache.FundPortfolio(context.Background(), "110022")
	if err != nil {
		t.Fatalf("取数失败: %v", err)
	}
	first.Holdings[0].WeightPct = 999

	second, err := cache.FundPortfolio(context.Background(), "110022")
	if err != nil {
		t.Fatalf("取数失败: %v", err)
	}
	if second.Holdings[0].WeightPct == 999 {
		t.Fatal("调用方改到了缓存里的切片")
	}
}

// One unreachable fund degrades to "could not see through this one", never to a
// portfolio-wide failure: a look-through that refuses to answer because a
// single fund timed out is less useful than one that says which fund is missing.
func TestFetchFundPortfoliosReportsPerCodeReasonsInsteadOfFailing(t *testing.T) {
	stub := newStubSource()
	stub.fail["999999"] = errors.New("上游返回 404")

	disclosures, reasons := FetchFundPortfolios(context.Background(), stub,
		[]string{"110022", "999999", "005827"}, 5*time.Second)

	if len(disclosures) != 2 {
		t.Fatalf("期望 2 只基金有披露，得到 %d", len(disclosures))
	}
	if reasons["999999"] != "上游返回 404" {
		t.Fatalf("失败原因应原样带出，得到 %q", reasons["999999"])
	}
	if _, ok := disclosures["999999"]; ok {
		t.Fatal("失败的基金不应出现在披露里")
	}
}

func TestFetchFundPortfoliosRespectsTheConcurrencyLimit(t *testing.T) {
	stub := newStubSource()
	stub.delay = 20 * time.Millisecond

	codes := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		codes = append(codes, string(rune('A'+i)))
	}
	FetchFundPortfolios(context.Background(), stub, codes, 5*time.Second)

	if peak := atomic.LoadInt64(&stub.peak); peak > FundPortfolioConcurrency {
		t.Fatalf("并发上限是 %d，实际峰值 %d", FundPortfolioConcurrency, peak)
	}
}

func TestFetchFundPortfoliosNormalizesCodes(t *testing.T) {
	stub := newStubSource()
	disclosures, _ := FetchFundPortfolios(context.Background(), stub, []string{" 110022 "}, time.Second)
	if _, ok := disclosures["110022"]; !ok {
		t.Fatalf("代码应被规范化后再作键，得到 %v", disclosures)
	}
}
