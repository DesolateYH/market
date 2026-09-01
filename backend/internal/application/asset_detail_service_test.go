package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubAssetPortfolios struct {
	portfolios []domain.Portfolio
	err        error
}

func (s stubAssetPortfolios) List(context.Context, string) ([]domain.Portfolio, error) {
	return s.portfolios, s.err
}

type stubAssetFund struct {
	disclosures map[string]domain.FundPortfolio
}

func (s stubAssetFund) FundPortfolios(_ context.Context, codes []string, _ time.Duration) (map[string]domain.FundPortfolio, map[string]string) {
	out := map[string]domain.FundPortfolio{}
	for _, code := range codes {
		if disclosure, ok := s.disclosures[code]; ok {
			out[code] = disclosure
		}
	}
	return out, map[string]string{}
}

type stubAssetNews struct {
	items      []domain.NewsItem
	gotKeyword string
}

func (s *stubAssetNews) List(_ context.Context, _, _, keyword string, _ int) ([]domain.NewsItem, error) {
	s.gotKeyword = keyword
	return s.items, nil
}

func assetPortfolios() []domain.Portfolio {
	return []domain.Portfolio{
		{ID: "p1", Name: "核心组合", Holdings: []domain.Holding{
			{Code: "110022", Name: "易方达消费", Amount: 6000},
			{Code: "005827", Amount: 4000},
		}},
		{ID: "p2", Name: "卫星组合", Holdings: []domain.Holding{
			{Code: "110022", Amount: 1000},
			{Code: "000961", Amount: 9000},
		}},
	}
}

func TestAssetDetailFindsEveryPortfolioHoldingIt(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.HeldIn) != 2 {
		t.Fatalf("期望在 2 个组合中找到，得到 %+v", detail.HeldIn)
	}
	if detail.TotalAmount != 7000 {
		t.Fatalf("合计持有期望 7000，得到 %.2f", detail.TotalAmount)
	}
	// The same ¥1,000 is a rounding error in one book and a tenth of another, so
	// the weight is per-portfolio rather than one number across them.
	if detail.HeldIn[0].WeightPct != 60 || detail.HeldIn[1].WeightPct != 10 {
		t.Fatalf("各组合内占比不对: %+v", detail.HeldIn)
	}
}

// The page is reachable from the watchlist and from a recommendation, neither of
// which implies a position. "You do not hold this" is the answer, not a 404.
func TestAssetDetailAnswersForACodeNobodyHolds(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
	})

	detail, err := service.Detail(context.Background(), "u1", "159915")
	if err != nil {
		t.Fatalf("未持有的代码不应报错: %v", err)
	}
	if len(detail.HeldIn) != 0 || detail.TotalAmount != 0 {
		t.Fatalf("未持有时应为空: %+v", detail)
	}
	if detail.Code != "159915" {
		t.Fatalf("代码应原样带回，得到 %q", detail.Code)
	}
}

// One upstream being down must not blank the page: the judgement history and the
// positions are still worth showing when the quote failed.
func TestAssetDetailSurvivesAFailedQuote(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{failFor: map[string]bool{"110022": true}},
		Verdicts: stubAskVerdicts{byCode: map[string][]domain.Verdict{
			"110022": {{Code: "110022", Action: domain.VerdictActionAdd}},
		}},
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("行情失败不应让整页失败: %v", err)
	}
	if detail.Quote != nil || detail.QuoteError == "" {
		t.Fatalf("行情失败应被记录而不是伪装成成功: %+v", detail)
	}
	if len(detail.HeldIn) != 2 || len(detail.Verdicts) != 1 {
		t.Fatalf("其他区块应照常返回: heldIn=%d verdicts=%d", len(detail.HeldIn), len(detail.Verdicts))
	}
	// The name still resolves from the holding row when the quote could not
	// provide it.
	if detail.Name != "易方达消费" {
		t.Fatalf("名称应回退到持仓里记的，得到 %q", detail.Name)
	}
}

// Chinese financial feeds write 易方达消费, never 110022, so searching by code
// returns nothing for every fund there is.
func TestAssetDetailSearchesNewsByNameNotCode(t *testing.T) {
	news := &stubAssetNews{items: []domain.NewsItem{{Title: "消费板块回暖"}}}
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		News:       news,
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if news.gotKeyword != "基金110022" {
		t.Fatalf("应按名称检索资讯，得到关键词 %q", news.gotKeyword)
	}
	if len(detail.News) != 1 {
		t.Fatalf("资讯未带回: %+v", detail.News)
	}
}

func TestAssetDetailSkipsTheNewsSearchWhenTheNameIsTooShort(t *testing.T) {
	news := &stubAssetNews{}
	service := NewAssetDetailService(AssetDetailServiceArgs{
		// No quotes and no holdings, so the name falls back to the code itself —
		// searching a feed for "X" would match everything.
		Portfolios: stubAssetPortfolios{},
		News:       news,
	})

	if _, err := service.Detail(context.Background(), "u1", "X"); err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if news.gotKeyword != "" {
		t.Fatalf("名称过短时不应检索资讯，得到 %q", news.gotKeyword)
	}
}

func TestAssetDetailCarriesTheFundDisclosure(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Fund: stubAssetFund{disclosures: map[string]domain.FundPortfolio{
			"110022": {FundCode: "110022", ReportDate: "2026-06-30",
				Holdings: []domain.FundHolding{{StockCode: "600519", StockName: "贵州茅台", WeightPct: 9.77}}},
		}},
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Disclosure == nil || detail.Disclosure.ReportDate != "2026-06-30" {
		t.Fatalf("十大重仓未带回: %+v", detail.Disclosure)
	}
}

func TestAssetDetailToleratesAFailedPortfolioList(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{err: errors.New("db down")},
		Quotes:     stubAskQuotes{},
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("组合列表失败不应让整页失败: %v", err)
	}
	if detail.Quote == nil {
		t.Fatal("行情区块应照常返回")
	}
}

func TestAssetDetailNormalizesTheCode(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
	})

	detail, err := service.Detail(context.Background(), "u1", "  110022  ")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Code != "110022" || len(detail.HeldIn) != 2 {
		t.Fatalf("代码应先规范化再匹配: %+v", detail)
	}
}

type stubAssetIndustry struct {
	industries map[string]domain.StockIndustry
	asked      []string
}

func (s *stubAssetIndustry) StockIndustries(_ context.Context, codes []string, _ time.Duration) (map[string]domain.StockIndustry, map[string]string) {
	s.asked = append(s.asked, codes...)
	out := map[string]domain.StockIndustry{}
	reasons := map[string]string{}
	for _, code := range codes {
		if industry, ok := s.industries[code]; ok {
			out[code] = industry
			continue
		}
		reasons[code] = "该代码没有所属行业板块"
	}
	return out, reasons
}

// "什么行业的" is the first question about a share and the page could not answer
// it, even though every other thing known about the code is gathered here.
func TestAssetDetailNamesTheIndustryOfAShare(t *testing.T) {
	industries := &stubAssetIndustry{industries: map[string]domain.StockIndustry{
		"600519": {Code: "600519", Name: "贵州茅台", Industry: "白酒Ⅱ"},
	}}
	// Held somewhere, so the page has a name of its own for the exchange's to
	// agree with. Without one there is nothing for the collision guard to check.
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Industries: industries,
		Portfolios: stubAssetPortfolios{portfolios: []domain.Portfolio{
			{ID: "p1", Name: "组合", Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台", Amount: 1000}}},
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "600519")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Industry != "白酒Ⅱ" {
		t.Fatalf("industry = %q", detail.Industry)
	}
}

// A fund has no industry board, and that is not an error worth showing. Every
// other source on this page degrades the same way.
func TestAssetDetailLeavesTheIndustryEmptyForAFund(t *testing.T) {
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Industries: &stubAssetIndustry{industries: map[string]domain.StockIndustry{}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "005827")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Industry != "" {
		t.Fatalf("industry = %q, want empty", detail.Industry)
	}
}

// Same six-digit collision as the industry mix: 000001 is 华夏成长混合 to the fund
// API and 平安银行 to the exchange. The page has both names in hand, so it can
// tell they disagree — and 「所属行业 银行Ⅱ」 under the title 华夏成长混合 is worse
// than no industry at all.
func TestAssetDetailRefusesAnIndustryForACodeWhoseNamesDisagree(t *testing.T) {
	industries := &stubAssetIndustry{industries: map[string]domain.StockIndustry{
		"000001": {Code: "000001", Name: "平安银行", Industry: "银行Ⅱ"},
	}}
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Industries: industries,
		Portfolios: stubAssetPortfolios{portfolios: []domain.Portfolio{
			{ID: "p1", Name: "组合", Holdings: []domain.Holding{{Code: "000001", Name: "华夏成长混合", Amount: 1000}}},
		}},
	})

	detail, err := svc.Detail(context.Background(), "u1", "000001")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Industry != "" {
		t.Fatalf("industry = %q for a fund that shares a stock's code", detail.Industry)
	}
	if detail.Name != "华夏成长混合" {
		t.Fatalf("name = %q; the exchange's name must not overwrite the holding's", detail.Name)
	}
}

// The collision guard reads a name against a name. With no name of our own —
// the quote failed and nobody holds the code — NamesAgree has nothing to
// contradict and says yes, and the page adopts both the industry and the name
// from whatever the exchange board happens to list under those six digits.
func TestAssetDetailRefusesAnIndustryWhenItHasNoNameToCheckAgainst(t *testing.T) {
	industries := &stubAssetIndustry{industries: map[string]domain.StockIndustry{
		"000001": {Code: "000001", Name: "平安银行", Industry: "银行Ⅱ"},
	}}
	svc := NewAssetDetailService(AssetDetailServiceArgs{
		Industries: industries,
		Quotes:     stubAskQuotes{failFor: map[string]bool{"000001": true}},
		Portfolios: stubAssetPortfolios{},
	})

	detail, err := svc.Detail(context.Background(), "u1", "000001")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Industry != "" {
		t.Fatalf("industry = %q with no name to check the exchange's against", detail.Industry)
	}
	// The name drives the news search too, so adopting it would also fill the
	// page with 平安银行 headlines under a title nobody confirmed.
	if detail.Name != "000001" {
		t.Fatalf("name = %q; the exchange's name is a guess when we have nothing to compare", detail.Name)
	}
}

// 合计持有 has to mean the same thing here as it does on the dashboard and in the
// 全部持仓 card: what the account holds now. A retired book's position is history.
func TestAssetDetailLeavesArchivedBooksOutOfWhatIsHeld(t *testing.T) {
	books := append(assetPortfolios(), retiredBook("p3", domain.Holding{Code: "110022", Amount: 5000}))
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: books},
		Quotes:     stubAskQuotes{},
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.TotalAmount != 7000 {
		t.Fatalf("合计持有 = %.2f，退役账里的 5000 不该算进来", detail.TotalAmount)
	}
	for _, entry := range detail.HeldIn {
		if entry.PortfolioID == "p3" {
			t.Fatalf("已归档的账出现在持有列表里: %+v", detail.HeldIn)
		}
	}
	// Named rather than merely dropped: someone who remembers holding more of this
	// is owed an explanation of where the rest went.
	if detail.ArchivedAmount != 5000 || detail.ArchivedBooks != 1 {
		t.Fatalf("归档部分没有交代: amount=%.2f books=%d", detail.ArchivedAmount, detail.ArchivedBooks)
	}
}

func TestAssetDetailSaysNothingAboutArchivedBooksWhenThereAreNone(t *testing.T) {
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
	})

	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.ArchivedAmount != 0 || detail.ArchivedBooks != 0 {
		t.Fatalf("amount=%.2f books=%d", detail.ArchivedAmount, detail.ArchivedBooks)
	}
}

// stubAssetScorer stands in for the verdict service.
type stubAssetScorer struct {
	score  VerdictCodeScore
	err    error
	called string
}

func (s *stubAssetScorer) ScoreByCode(_ context.Context, _, code string) (VerdictCodeScore, error) {
	s.called = code
	return s.score, s.err
}

type stubAssetVerdicts struct{ items []domain.Verdict }

func (s stubAssetVerdicts) ListByCode(context.Context, string, string, int) ([]domain.Verdict, error) {
	return s.items, nil
}

func assetDetailWithScorer(t *testing.T, verdicts []domain.Verdict, scorer *stubAssetScorer) AssetDetail {
	t.Helper()
	service := NewAssetDetailService(AssetDetailServiceArgs{
		Portfolios: stubAssetPortfolios{portfolios: assetPortfolios()},
		Quotes:     stubAskQuotes{},
		Verdicts:   stubAssetVerdicts{items: verdicts},
		Scorer:     scorer,
	})
	detail, err := service.Detail(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	return detail
}

// The account-wide scorecard averages away the only question worth asking on one
// holding's page: has this analysis been right about THIS one.
func TestAssetDetailCarriesTheScoreForThisCode(t *testing.T) {
	scorer := &stubAssetScorer{score: VerdictCodeScore{Total: 4, Scored: 3, CorrectCount: 2, WrongCount: 1}}
	detail := assetDetailWithScorer(t,
		[]domain.Verdict{{ID: "v1", Code: "110022", Action: domain.VerdictActionAdd}}, scorer)

	if detail.VerdictScore == nil {
		t.Fatal("no score attached")
	}
	if detail.VerdictScore.CorrectCount != 2 || detail.VerdictScore.WrongCount != 1 {
		t.Fatalf("score = %+v", detail.VerdictScore)
	}
	if scorer.called != "110022" {
		t.Fatalf("scored %q", scorer.called)
	}
}

// Nothing to settle means no upstream work: settling costs a net value history read.
func TestAssetDetailDoesNotScoreACodeWithNoJudgements(t *testing.T) {
	scorer := &stubAssetScorer{}
	detail := assetDetailWithScorer(t, nil, scorer)

	if scorer.called != "" {
		t.Fatalf("settled a code with no judgements: %q", scorer.called)
	}
	if detail.VerdictScore != nil {
		t.Fatalf("score = %+v, want nil", detail.VerdictScore)
	}
}

// The score is context; the judgements are the content. A failed settlement leaves
// the rows unlabelled rather than taking the page down — and nil rather than a
// zeroed struct, which would read as "judged and never once right".
func TestAssetDetailSurvivesAFailedSettlement(t *testing.T) {
	scorer := &stubAssetScorer{err: errors.New("upstream down")}
	detail := assetDetailWithScorer(t,
		[]domain.Verdict{{ID: "v1", Code: "110022", Action: domain.VerdictActionAdd}}, scorer)

	if detail.VerdictScore != nil {
		t.Fatalf("a failed settlement was published as a score: %+v", detail.VerdictScore)
	}
	if len(detail.Verdicts) != 1 {
		t.Fatal("the judgements themselves must still be there")
	}
}
