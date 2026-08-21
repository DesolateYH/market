package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubRouter struct {
	route  AssistantRoute
	err    error
	gotReq AssistantRouteRequest
	calls  int
}

func (s *stubRouter) Route(_ context.Context, req AssistantRouteRequest, _ domain.AIConfig) (AssistantRoute, error) {
	s.calls++
	s.gotReq = req
	return s.route, s.err
}

type stubExtractors struct {
	trade      domain.TradeProposal
	trades     []domain.TradeProposal
	holdings   domain.HoldingsProposal
	watchlist  domain.WatchlistProposal
	alert      domain.AlertProposal
	alertPatch domain.AlertPatchProposal
	err        error
	gotReq     AssistantExtractRequest
}

func (s *stubExtractors) AlertPatch(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.AlertPatchProposal, error) {
	s.gotReq = req
	return s.alertPatch, s.err
}

func (s *stubExtractors) Trade(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) ([]domain.TradeProposal, error) {
	s.gotReq = req
	if s.err != nil {
		return nil, s.err
	}
	if len(s.trades) > 0 {
		return s.trades, nil
	}
	if s.trade.Side == "" && s.trade.Code == "" {
		return nil, nil
	}
	return []domain.TradeProposal{s.trade}, nil
}
func (s *stubExtractors) Holdings(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.HoldingsProposal, error) {
	s.gotReq = req
	return s.holdings, s.err
}
func (s *stubExtractors) Watchlist(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.WatchlistProposal, error) {
	s.gotReq = req
	return s.watchlist, s.err
}
func (s *stubExtractors) Alert(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.AlertProposal, error) {
	s.gotReq = req
	return s.alert, s.err
}

type stubAssistantAsk struct {
	result AskResult
	err    error
	gotCmd AskCommand
}

func (s *stubAssistantAsk) Ask(_ context.Context, _ string, cmd AskCommand) (AskResult, error) {
	s.gotCmd = cmd
	return s.result, s.err
}

// stubAssistantConfig is the AI config the turn runs against. Per-user, like every
// other caller of ConfigSource: this app configures AI per account.
type stubAssistantConfig struct{}

func (stubAssistantConfig) GetAIConfig(context.Context, string) (domain.AIConfig, error) {
	return domain.AIConfig{
		Provider:  domain.AIProviderOpenAICompatible,
		BaseURL:   "https://example.invalid/v1",
		APIKey:    "k",
		ModelName: "m",
	}, nil
}

func (stubAssistantConfig) GetSourceConfig(context.Context) (domain.SourceConfig, error) {
	return domain.DefaultSourceConfig(), nil
}

func turnService(router *stubRouter, ex *stubExtractors, ask *stubAssistantAsk, books []domain.Portfolio) *AssistantService {
	args := AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: books},
		Router:     router,
		Extractors: ex,
		Config:     stubAssistantConfig{},
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	}
	// A nil *stubAssistantAsk in an interface field is not nil, and the service
	// checks for an unwired port — so only set it when there is one.
	if ask != nil {
		args.Ask = ask
	}
	return NewAssistantService(args)
}

func mainBook() []domain.Portfolio {
	return []domain.Portfolio{{ID: "p1", Name: "主组合", Holdings: []domain.Holding{
		{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000},
	}}}
}

func TestTurnProducesATradeProposal(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000,
	}}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "昨天买了 1000 块 110022"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 1 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	p := got.Proposals[0]
	if p.Kind != domain.ProposalAddTrade || p.PortfolioID != "p1" || len(p.Problems) != 0 {
		t.Fatalf("proposal = %+v", p)
	}
	// 卡片要能一眼看出它理解成了什么。
	if !strings.Contains(p.Summary, domain.ProposalAddTrade.Label()) {
		t.Fatalf("summary = %q", p.Summary)
	}
}

// 校验在 turn 时就跑，好让卡片立刻显示问题——而不是等用户点了确认才说不行。
func TestTurnAttachesProblemsWithoutRefusingTheTurn(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 0,
	}}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了 110022"})
	if err != nil {
		t.Fatalf("a proposal with problems must still come back: %v", err)
	}
	if len(got.Proposals) != 1 || len(got.Proposals[0].Problems) == 0 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
}

// 账本不明确时留空，让前端出选择器。模型猜错账本会把钱记到别人身上。
func TestTurnLeavesTheBookEmptyWhenTheRouterCouldNotTell(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000,
	}}
	got, _ := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了 1000 块 110022"})
	if got.Proposals[0].PortfolioID != "" {
		t.Fatalf("portfolio id = %q, want it left for the UI to ask", got.Proposals[0].PortfolioID)
	}
}

// provider 挂了是 error（handler 转 5xx）；这和「没读懂」必须能分开。
func TestTurnReturnsAnErrorWhenTheProviderFails(t *testing.T) {
	router := &stubRouter{err: errors.New("upstream down")}
	if _, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "x"}); err == nil {
		t.Fatal("expected a provider failure to be an error")
	}
}

// 解析不出来是一次正常的回复：对话继续，只是没有提案。
func TestTurnRepliesRatherThanFailingWhenExtractionCannotBeParsed(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{err: errors.New("parse assistant trade JSON: unexpected end of input")}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "x"})
	if err != nil {
		t.Fatalf("an unparseable extraction must not fail the turn: %v", err)
	}
	if len(got.Proposals) != 0 || got.Reply == "" {
		t.Fatalf("result = %+v", got)
	}
}

func TestTurnRoutesAskToTheAskService(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk, PortfolioID: "p1"}}
	ask := &stubAssistantAsk{result: AskResult{Answer: "最危险的是 110022"}}
	got, err := turnService(router, &stubExtractors{}, ask, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "哪个持仓最危险"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if got.Reply != "最危险的是 110022" || len(got.Proposals) != 0 {
		t.Fatalf("result = %+v", got)
	}
	if ask.gotCmd.PortfolioID != "p1" {
		t.Fatalf("ask went to book %q", ask.gotCmd.PortfolioID)
	}
}

// 问答仍是按单个组合答的。有好几个组合而说不出是哪个时要明说，而不是挑一个去答。
func TestTurnAsksWhichPortfolioWhenThereIsMoreThanOne(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk}}
	ask := &stubAssistantAsk{}
	books := []domain.Portfolio{
		{ID: "p1", Name: "主组合"},
		{ID: "p2", Name: "卫星组合"},
	}
	got, _ := turnService(router, &stubExtractors{}, ask, books).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "持仓集中度怎么样"})
	if ask.gotCmd.Question != "" {
		t.Fatal("answered without knowing which portfolio")
	}
	if !strings.Contains(got.Reply, "哪个组合") {
		t.Fatalf("reply = %q", got.Reply)
	}
	// 账户级的合计问题不需要指定组合，所以这条回复不能读起来像「什么都得先选一本账」。
	if !strings.Contains(got.Reply, "整个账户的合计") {
		t.Fatalf("reply hides the scope that needs no portfolio: %q", got.Reply)
	}
	// 「买什么」是这条分支最常撞上的问题，而打开一个组合并不能答它。指错路比拒答更糟。
	if !strings.Contains(got.Reply, "调仓建议") {
		t.Fatalf("reply does not point at the feature that answers 「买什么」: %q", got.Reply)
	}
}

// 只有一个在用的组合时，「哪一个」没有歧义，服务端手里就有答案。拒答等于问一个
// 自己已经知道答案的问题。
func TestTurnAnswersFromTheOnlyPortfolioThereIs(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk}}
	ask := &stubAssistantAsk{result: AskResult{Answer: "最危险的是 110022"}}
	got, err := turnService(router, &stubExtractors{}, ask, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "哪个持仓最危险"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if ask.gotCmd.PortfolioID != "p1" {
		t.Fatalf("ask went to %q, want the only portfolio", ask.gotCmd.PortfolioID)
	}
	// 用了哪一个要说出来——这是补全，不是静默猜测。
	if !strings.Contains(got.Reply, "主组合") {
		t.Fatalf("reply does not disclose which portfolio it used: %q", got.Reply)
	}
}

// 归档的组合不算「在用」，所以只剩一个在用的时候仍然走上面那条补全。
func TestTurnIgnoresArchivedPortfoliosWhenThereIsOnlyOneLive(t *testing.T) {
	at := assistantArchivedAt()
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk}}
	ask := &stubAssistantAsk{result: AskResult{Answer: "还行"}}
	books := []domain.Portfolio{
		{ID: "p1", Name: "主组合"},
		{ID: "done", Name: "退役", ArchivedAt: &at},
	}
	if _, err := turnService(router, &stubExtractors{}, ask, books).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "怎么样"}); err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if ask.gotCmd.PortfolioID != "p1" {
		t.Fatalf("ask went to %q", ask.gotCmd.PortfolioID)
	}
}

// 一个组合都没有时说的是「先建一个」，不是「告诉我是哪个」——后者无从回答。
func TestTurnSaysThereIsNoPortfolioYet(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk}}
	ask := &stubAssistantAsk{}
	got, _ := turnService(router, &stubExtractors{}, ask, nil).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "我持仓怎么样"})
	if ask.gotCmd.Question != "" {
		t.Fatal("answered with no portfolio at all")
	}
	if !strings.Contains(got.Reply, "还没有建过组合") {
		t.Fatalf("reply = %q", got.Reply)
	}
}

func TestTurnPassesTheRouterReplyThroughForUnknown(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown, Reply: "没说是哪只标的"}}
	got, _ := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了点"})
	if got.Reply != "没说是哪只标的" || len(got.Proposals) != 0 {
		t.Fatalf("result = %+v", got)
	}
}

// 抽取器要拿到今天的日期和目标账本的行，否则「昨天」和「改哪一行」都无从判断。
func TestTurnGivesTheExtractorTodayAndTheTargetBook(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentPatchHoldings, PortfolioID: "p1"}}
	ex := &stubExtractors{holdings: domain.HoldingsProposal{}}
	if _, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "改一下"}); err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if ex.gotReq.Today != "2026-08-20" {
		t.Fatalf("today = %q", ex.gotReq.Today)
	}
	if len(ex.gotReq.Book.Holdings) != 1 || ex.gotReq.Book.Holdings[0].Code != "110022" {
		t.Fatalf("book = %+v", ex.gotReq.Book)
	}
}

// 路由要看得到索引和当前账本。
func TestTurnGivesTheRouterTheIndex(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown}}
	if _, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "x", CurrentPortfolioID: "p1"}); err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(router.gotReq.Index.Books) != 1 || router.gotReq.CurrentPortfolioID != "p1" {
		t.Fatalf("route request = %+v", router.gotReq)
	}
}

func TestTurnRejectsAnEmptyMessage(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown}}
	if _, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "   "}); err == nil {
		t.Fatal("expected an empty message to be refused")
	}
}

// 没配 AI 时要给出「AI 配置无效」那条哨兵，好让 handler 答 400 加 domain 原话——
// 一个 500 读起来像 app 有 bug，而不是像一个待填的设置。
type stubUnconfiguredAI struct{}

func (stubUnconfiguredAI) GetAIConfig(context.Context, string) (domain.AIConfig, error) {
	return domain.AIConfig{}, nil
}

func (stubUnconfiguredAI) GetSourceConfig(context.Context) (domain.SourceConfig, error) {
	return domain.DefaultSourceConfig(), nil
}

func TestTurnSaysTheAIIsNotConfiguredRatherThanFailingLater(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown}}
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Router:     router,
		Extractors: &stubExtractors{},
		Config:     stubUnconfiguredAI{},
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})

	_, err := svc.Turn(context.Background(), "u1", AssistantTurnCommand{Message: "记一笔"})
	if !errors.Is(err, domain.ErrInvalidAIConfig) {
		t.Fatalf("err = %v, want it to wrap ErrInvalidAIConfig", err)
	}
	// 没配就别去打 provider。
	if router.calls != 0 {
		t.Fatalf("routed %d times with no AI configured", router.calls)
	}
}

type stubAssistantAskAccount struct {
	result AskResult
	err    error
	gotCmd AskCommand
	calls  int
}

func (s *stubAssistantAskAccount) AskAccount(_ context.Context, _ string, cmd AskCommand) (AskResult, error) {
	s.calls++
	s.gotCmd = cmd
	return s.result, s.err
}

// 「我一共交了多少手续费」以前落在按组合的问答上，然后被「先告诉我是哪个组合」挡掉，
// 而这个问题本来就答不了那个要求。
func TestTurnRoutesAnAccountQuestionToTheAccountScope(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAskAccount}}
	acct := &stubAssistantAskAccount{result: AskResult{
		Answer:       "一共 42.50 元手续费。",
		ContextNotes: []string{"账户里有 1 本已归档组合"},
	}}
	ask := &stubAssistantAsk{}
	service := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: []domain.Portfolio{
			{ID: "p1", Name: "主组合"}, {ID: "p2", Name: "卫星组合"},
		}},
		Router: router, Extractors: &stubExtractors{}, Config: stubAssistantConfig{},
		Ask: ask, AskAccount: acct,
	})

	got, err := service.Turn(context.Background(), "u1",
		AssistantTurnCommand{Message: "我一共交了多少手续费"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if acct.calls != 1 {
		t.Fatalf("account ask calls = %d, want 1", acct.calls)
	}
	if ask.gotCmd.Question != "" {
		t.Fatal("an account-wide question must not be sent to the per-book ask")
	}
	if !strings.Contains(got.Reply, "42.50") {
		t.Fatalf("reply = %q", got.Reply)
	}
	// 限制走的是和按组合问答同一条通道：答案依赖什么，要说出来。
	if !strings.Contains(got.Reply, "已归档") {
		t.Fatalf("reply drops the caveats the answer rests on: %q", got.Reply)
	}
	if len(got.Proposals) != 0 {
		t.Fatalf("a question must not produce proposals: %+v", got.Proposals)
	}
}

func TestTurnCarriesHistoryIntoTheAccountAsk(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAskAccount}}
	acct := &stubAssistantAskAccount{result: AskResult{Answer: "核心组合"}}
	service := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Router:     router, Extractors: &stubExtractors{}, Config: stubAssistantConfig{},
		AskAccount: acct,
	})

	if _, err := service.Turn(context.Background(), "u1", AssistantTurnCommand{
		Message: "那第二呢",
		History: []AssistantTurnMessage{
			{Role: "user", Content: "哪本账赚最多"}, {Role: "assistant", Content: "主组合"},
		},
	}); err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(acct.gotCmd.History) != 1 || acct.gotCmd.History[0].Question != "哪本账赚最多" {
		t.Fatalf("history = %+v", acct.gotCmd.History)
	}
}

// 没接线时说清楚这一版答不了，而不是掉回按组合问答去要一个组合 id——那正是这条路要
// 修掉的死胡同。
func TestTurnSaysAccountScopeIsUnavailableWhenNotWired(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAskAccount}}
	got, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "我一共赚了多少"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if !strings.Contains(got.Reply, "还答不了") {
		t.Fatalf("reply = %q", got.Reply)
	}
	if len(got.Proposals) != 0 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
}

// 一句话里两笔，以前只回一张卡——另一笔静默消失，而用户确认完那张卡会以为两笔都记上了。
func TestTurnProducesOneProposalPerTradeInTheSentence(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trades: []domain.TradeProposal{
		{Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500)},
		{Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-08-18", Amount: 500, Shares: shares(200)},
	}}
	got, err := turnService(router, ex, nil, mainBook()).Turn(context.Background(), "u1",
		AssistantTurnCommand{Message: "昨天买了 1000 块 110022，前天卖了 500 块 005827"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 2 {
		t.Fatalf("proposals = %+v, want one per trade", got.Proposals)
	}
	for i, p := range got.Proposals {
		if p.PortfolioID != "p1" {
			t.Fatalf("proposal %d went to book %q", i, p.PortfolioID)
		}
		if len(p.Problems) != 0 {
			t.Fatalf("proposal %d problems = %v", i, p.Problems)
		}
	}
	if got.Proposals[1].Trade.Code != "005827" {
		t.Fatalf("second proposal = %+v", got.Proposals[1].Trade)
	}
	// 多张卡时要说一句，否则三张卡就这么出现，没有东西说它们都来自那一句话。
	if !strings.Contains(got.Reply, "2 笔") {
		t.Fatalf("reply = %q", got.Reply)
	}
}

// 每一笔各自校验：一笔写错了不该把另一笔一起挡掉。
func TestTurnValidatesEachTradeOnItsOwn(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trades: []domain.TradeProposal{
		{Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500)},
		{Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-08-18", Amount: 0},
	}}
	got, _ := turnService(router, ex, nil, mainBook()).Turn(context.Background(), "u1",
		AssistantTurnCommand{Message: "买了 1000 块 110022，还卖了点 005827"})
	if len(got.Proposals) != 2 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	if len(got.Proposals[0].Problems) != 0 {
		t.Fatalf("the good row got blocked: %v", got.Proposals[0].Problems)
	}
	if len(got.Proposals[1].Problems) == 0 {
		t.Fatal("the bad row was accepted")
	}
}

// 一笔都没抽出来时说没读懂，而不是给一张空卡。
func TestTurnRepliesWhenNoTradeWasFound(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trades: []domain.TradeProposal{}}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "记一下"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 0 || got.Reply == "" {
		t.Fatalf("result = %+v", got)
	}
}

type stubAssistantLedger struct {
	byBook map[string][]domain.Trade
	err    error
	calls  int
}

func (s *stubAssistantLedger) ListByPortfolio(_ context.Context, _, portfolioID string) ([]domain.Trade, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return s.byBook[portfolioID], nil
}

func duplicateReadyService(ledger *stubAssistantLedger, router *stubRouter, ex *stubExtractors) *AssistantService {
	return NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Router:     router, Extractors: ex, Config: stubAssistantConfig{},
		Ledger: ledger,
		Now:    func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})
}

// CSV 导入会说「这几行账里已经有了」，单笔记流水却不会——而同一句话说两遍、同一张
// 成交截图发两次，比重复上传一个文件还容易。翻倍之后的账本内部完全自洽，屏幕上没有
// 任何东西不对。
func TestTurnWarnsWhenTheLedgerAlreadyHasThisTrade(t *testing.T) {
	existing := domain.Trade{
		PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy,
		TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}
	ledger := &stubAssistantLedger{byBook: map[string][]domain.Trade{"p1": {existing}}}
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}}

	got, err := duplicateReadyService(ledger, router, ex).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "昨天买了 1000 块 110022，500 份"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 1 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	p := got.Proposals[0]
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "已经有") {
		t.Fatalf("warnings = %v", p.Warnings)
	}
	// 提醒不是拒绝：同一天同一金额买两笔是合法的，挡住它会挡住真实操作。
	if len(p.Problems) != 0 {
		t.Fatalf("a duplicate must not block the button: %v", p.Problems)
	}
}

// 一笔和账里已有的都不一样，就不要挂提醒——一个永远在的提醒等于没有提醒。
func TestTurnDoesNotWarnAboutADifferentTrade(t *testing.T) {
	ledger := &stubAssistantLedger{byBook: map[string][]domain.Trade{"p1": {{
		PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy,
		TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}}}}
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		// 同一天同一只，金额不同。
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 2000, Shares: shares(1000),
	}}

	got, _ := duplicateReadyService(ledger, router, ex).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "又买了 2000"})
	if len(got.Proposals[0].Warnings) != 0 {
		t.Fatalf("warnings = %v", got.Proposals[0].Warnings)
	}
}

// 一次读出两笔一模一样的，多半是同一行被读了两遍。这一次里就要说，而不是等到写完。
func TestTurnWarnsAboutTwoIdenticalRowsInTheSameTurn(t *testing.T) {
	row := domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}
	ledger := &stubAssistantLedger{byBook: map[string][]domain.Trade{}}
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trades: []domain.TradeProposal{row, row}}

	got, _ := duplicateReadyService(ledger, router, ex).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了两次一样的"})
	if len(got.Proposals) != 2 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	if len(got.Proposals[0].Warnings) != 0 {
		t.Fatalf("the first row is not a duplicate of anything: %v", got.Proposals[0].Warnings)
	}
	if len(got.Proposals[1].Warnings) == 0 {
		t.Fatal("the second identical row went unremarked")
	}
}

// 流水读不到就不提醒，也不因此毁掉这一轮：提醒是加分项，记这一笔才是目的。
func TestTurnStillProposesWhenTheLedgerCannotBeRead(t *testing.T) {
	ledger := &stubAssistantLedger{err: errors.New("数据库超时")}
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}}

	got, err := duplicateReadyService(ledger, router, ex).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "昨天买了 1000 块 110022"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 1 || len(got.Proposals[0].Warnings) != 0 {
		t.Fatalf("result = %+v", got)
	}
}

// 账本没定下来时不去读流水：读哪一本都不对，而且那是一次白花的查询。
func TestTurnSkipsTheDuplicateCheckWithoutABook(t *testing.T) {
	ledger := &stubAssistantLedger{byBook: map[string][]domain.Trade{}}
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}}

	duplicateReadyService(ledger, router, ex).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了 1000 块 110022"})
	if ledger.calls != 0 {
		t.Fatalf("read the ledger %d times with no book chosen", ledger.calls)
	}
}

// 第八批拒绝重复规则时说的是「改那条就行」，而抽屉当时改不了——它只能建、不能关也
// 不能调。
func TestTurnProducesAnAlertPatchWithBeforeAndAfter(t *testing.T) {
	off := false
	newThreshold := 3.0
	router := &stubRouter{route: AssistantRoute{Intent: IntentPatchAlert}}
	ex := &stubExtractors{alertPatch: domain.AlertPatchProposal{
		RuleID: "r1", RuleName: "回撤提醒", Enabled: &off, Threshold: &newThreshold,
	}}
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Alerts: stubAssistantAlerts{rules: []domain.AlertRule{
			{ID: "r1", Name: "回撤提醒", Enabled: true, Threshold: 5},
		}},
		Router: router, Extractors: ex, Config: stubAssistantConfig{},
		Now: func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})

	got, err := svc.Turn(context.Background(), "u1",
		AssistantTurnCommand{Message: "把回撤提醒关掉，阈值也改成 3"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 1 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	p := got.Proposals[0]
	if p.Kind != domain.ProposalPatchAlert || p.AlertPatch == nil {
		t.Fatalf("proposal = %+v", p)
	}
	if len(p.Problems) != 0 {
		t.Fatalf("problems = %v", p.Problems)
	}
	// before/after 由服务端填，不问模型——它最多只能从索引里念一遍，最糟会编。
	if p.AlertPatch.BeforeEnabled == nil || *p.AlertPatch.BeforeEnabled != true {
		t.Fatalf("before enabled = %v, want true", p.AlertPatch.BeforeEnabled)
	}
	if p.AlertPatch.BeforeThreshold == nil || *p.AlertPatch.BeforeThreshold != 5 {
		t.Fatalf("before threshold = %v, want 5", p.AlertPatch.BeforeThreshold)
	}
}

// 认不出是哪一条就留空，让界面去问——改错一条规则等于把另一个提醒悄悄关掉。
func TestTurnLeavesTheRuleUnresolvedWhenItCannotTell(t *testing.T) {
	off := false
	router := &stubRouter{route: AssistantRoute{Intent: IntentPatchAlert}}
	ex := &stubExtractors{alertPatch: domain.AlertPatchProposal{Enabled: &off}}
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Router:     router, Extractors: ex, Config: stubAssistantConfig{},
		Now: func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})

	got, _ := svc.Turn(context.Background(), "u1", AssistantTurnCommand{Message: "把那个提醒关掉"})
	if len(got.Proposals) != 1 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	if len(got.Proposals[0].Problems) == 0 {
		t.Fatal("a patch that does not know which rule was accepted")
	}
}
