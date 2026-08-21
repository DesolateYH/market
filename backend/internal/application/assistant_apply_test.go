package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type spyTrades struct {
	gotBook string
	gotCmd  TradeCommand
	calls   int
}

func (s *spyTrades) Create(_ context.Context, _, portfolioID string, cmd TradeCommand) (string, error) {
	s.calls++
	s.gotBook, s.gotCmd = portfolioID, cmd
	return "t1", nil
}

type spyBookWriter struct {
	gotID  string
	gotCmd UpdatePortfolioCommand
	calls  int
}

func (s *spyBookWriter) Update(_ context.Context, _, id string, cmd UpdatePortfolioCommand) error {
	s.calls++
	s.gotID, s.gotCmd = id, cmd
	return nil
}

type spyWatchlists struct {
	lists     []domain.Watchlist
	created   []WatchlistCommand
	updatedID string
	updated   []WatchlistCommand
}

func (s *spyWatchlists) List(context.Context, string) ([]domain.Watchlist, error) {
	return s.lists, nil
}
func (s *spyWatchlists) Create(_ context.Context, _ string, cmd WatchlistCommand) (string, error) {
	s.created = append(s.created, cmd)
	return "w1", nil
}
func (s *spyWatchlists) Update(_ context.Context, _, id string, cmd WatchlistCommand) error {
	s.updatedID = id
	s.updated = append(s.updated, cmd)
	return nil
}

type spyAlerts struct {
	created []domain.AlertRule
	err     error
	// stored is the rule GetRule answers with, and updated is what UpdateRule got.
	stored    domain.AlertRule
	getErr    error
	updateErr error
	updated   []domain.AlertRule
}

func (s *spyAlerts) CreateRule(_ context.Context, _ string, rule domain.AlertRule) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	s.created = append(s.created, rule)
	return "a1", nil
}

func (s *spyAlerts) GetRule(_ context.Context, _, id string) (domain.AlertRule, error) {
	if s.getErr != nil {
		return domain.AlertRule{}, s.getErr
	}
	rule := s.stored
	rule.ID = id
	return rule, nil
}

func (s *spyAlerts) UpdateRule(_ context.Context, _, _ string, rule domain.AlertRule) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	s.updated = append(s.updated, rule)
	return nil
}

// richBook has every field Update could wipe if the apply forgets to carry it.
func richBook() domain.Portfolio {
	return domain.Portfolio{
		ID: "p1", Name: "主组合", Description: "长期持有", CashAmount: 500,
		RiskProfile: domain.RiskProfileAggressive,
		Holdings: []domain.Holding{
			{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000, HoldingGain: 1000},
			{Code: "005827", Name: "易方达蓝筹", Amount: 4000},
		},
	}
}

func applyService(trades *spyTrades, books *spyBookWriter, lists *spyWatchlists, alerts *spyAlerts) *AssistantService {
	args := AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: []domain.Portfolio{richBook()}},
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	}
	// A typed nil in an interface field is not nil, and the service checks whether a
	// port is wired — so only set the ones this case actually provides.
	if trades != nil {
		args.Trades = trades
	}
	if books != nil {
		args.BookWriter = books
	}
	if lists != nil {
		args.WatchlistWriter = lists
	}
	if alerts != nil {
		args.AlertWriter = alerts
	}
	return NewAssistantService(args)
}

func tradeProposal() domain.Proposal {
	shares := 500.0
	return domain.Proposal{
		Kind: domain.ProposalAddTrade, PortfolioID: "p1",
		Trade: &domain.TradeProposal{
			Code: "110022", Name: "易方达消费", Side: domain.TradeSideBuy,
			TradeDate: "2026-08-19", Amount: 1000, Shares: &shares, Fee: 1.5,
		},
	}
}

func TestApplyWritesATradeThroughTheTradeService(t *testing.T) {
	trades := &spyTrades{}
	got, err := applyService(trades, nil, nil, nil).Apply(context.Background(), "u1", tradeProposal())
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if trades.calls != 1 || trades.gotBook != "p1" {
		t.Fatalf("calls=%d book=%q", trades.calls, trades.gotBook)
	}
	if trades.gotCmd.Amount != 1000 || trades.gotCmd.Shares == nil || *trades.gotCmd.Shares != 500 {
		t.Fatalf("cmd = %+v", trades.gotCmd)
	}
	if got.Applied == "" {
		t.Fatal("apply said nothing about what it did")
	}
}

// 客户端可以编辑提案，所以服务端不能相信它送回来的任何东西——包括「没有 problems」。
func TestApplyRevalidatesEvenWhenTheClientStrippedTheProblems(t *testing.T) {
	trades := &spyTrades{}
	p := tradeProposal()
	p.Trade.Amount = 0 // 会被 NormalizeTrade 拒绝
	p.Problems = nil   // 客户端「清干净了」

	got, err := applyService(trades, nil, nil, nil).Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(got.Problems) == 0 {
		t.Fatal("a proposal that fails validation was applied")
	}
	if trades.calls != 0 {
		t.Fatal("something was written despite the validation failure")
	}
}

// 账本为空说明界面本该先问的没问，绝不能随便挑一本写进去。
func TestApplyRefusesAProposalWithNoBook(t *testing.T) {
	trades := &spyTrades{}
	p := tradeProposal()
	p.PortfolioID = ""

	got, _ := applyService(trades, nil, nil, nil).Apply(context.Background(), "u1", p)
	if len(got.Problems) == 0 || trades.calls != 0 {
		t.Fatalf("result = %+v calls=%d", got, trades.calls)
	}
}

// Update 收的是整本账。改一行时不把其余字段带回去，就等于顺手清空了名字、描述、
// 现金和风险档位。
func TestApplyPatchingOneRowKeepsEverythingElse(t *testing.T) {
	books := &spyBookWriter{}
	amount := 11000.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{
			{Code: "110022", Amount: &amount},
		}},
	}
	if _, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if books.calls != 1 || books.gotID != "p1" {
		t.Fatalf("calls=%d id=%q", books.calls, books.gotID)
	}
	cmd := books.gotCmd
	if cmd.Name != "主组合" || cmd.Description != "长期持有" || cmd.CashAmount != 500 {
		t.Fatalf("the apply wiped a field it was not asked to touch: %+v", cmd)
	}
	if cmd.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("risk profile = %q", cmd.RiskProfile)
	}
	if len(cmd.Holdings) != 2 {
		t.Fatalf("holdings = %+v", cmd.Holdings)
	}
	for _, h := range cmd.Holdings {
		if h.Code == "110022" && h.Amount != 11000 {
			t.Fatalf("the patched row = %+v", h)
		}
		// 没提到的那一行必须一个字节都没动。
		if h.Code == "005827" && h.Amount != 4000 {
			t.Fatalf("an untouched row was changed: %+v", h)
		}
	}
}

// 持有收益在别处就是「金额 − 成本」，改了金额不重算会让同一行出现两个矛盾的数。
func TestApplyPatchingAnAmountRecomputesTheGain(t *testing.T) {
	books := &spyBookWriter{}
	amount := 11000.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{{Code: "110022", Amount: &amount}}},
	}
	if _, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for _, h := range books.gotCmd.Holdings {
		if h.Code == "110022" && h.HoldingGain != 2000 {
			t.Fatalf("holding gain = %.2f, want 11000 − 9000", h.HoldingGain)
		}
	}
}

func TestApplyRemovingARowDropsIt(t *testing.T) {
	books := &spyBookWriter{}
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{{Code: "005827", Remove: true}}},
	}
	if _, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(books.gotCmd.Holdings) != 1 || books.gotCmd.Holdings[0].Code != "110022" {
		t.Fatalf("holdings = %+v", books.gotCmd.Holdings)
	}
}

// 名字对上了就往里追加，而不是建第二个同名名单。
func TestApplyAppendsToAnExistingWatchlist(t *testing.T) {
	lists := &spyWatchlists{lists: []domain.Watchlist{
		{ID: "w1", Name: "候选池", Items: []domain.WatchlistItem{{Code: "110022"}}},
	}}
	p := domain.Proposal{
		Kind: domain.ProposalWatchlistAdd,
		Watchlist: &domain.WatchlistProposal{
			Name: "候选池", Items: []domain.WatchlistItem{{Code: "600519", Note: "等回调"}},
		},
	}
	if _, err := applyService(nil, nil, lists, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(lists.created) != 0 {
		t.Fatalf("created a duplicate list: %+v", lists.created)
	}
	if lists.updatedID != "w1" || len(lists.updated) != 1 || len(lists.updated[0].Items) != 2 {
		t.Fatalf("update = %q %+v", lists.updatedID, lists.updated)
	}
}

func TestApplyCreatesAWatchlistThatDoesNotExist(t *testing.T) {
	lists := &spyWatchlists{}
	p := domain.Proposal{
		Kind:      domain.ProposalWatchlistAdd,
		Watchlist: &domain.WatchlistProposal{Name: "新池子", Items: []domain.WatchlistItem{{Code: "600519"}}},
	}
	if _, err := applyService(nil, nil, lists, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(lists.created) != 1 || lists.created[0].Name != "新池子" {
		t.Fatalf("created = %+v", lists.created)
	}
}

func TestApplyCreatesAnAlertRule(t *testing.T) {
	alerts := &spyAlerts{}
	p := domain.Proposal{
		Kind: domain.ProposalCreateAlert, PortfolioID: "p1",
		Alert: &domain.AlertProposal{Rule: domain.AlertRule{
			PortfolioID: "p1", Name: "茅台跌破 1600", Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Threshold: 1600, Code: "600519",
			Severity: domain.SeverityWarning, Enabled: true,
		}},
	}
	if _, err := applyService(nil, nil, nil, alerts).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(alerts.created) != 1 || alerts.created[0].Name != "茅台跌破 1600" {
		t.Fatalf("created = %+v", alerts.created)
	}
}

// 导入提案是一条深链，它的「执行」是用户去导入预览页确认，不是在这里写。
func TestApplyRefusesAnImportProposal(t *testing.T) {
	p := domain.Proposal{
		Kind: domain.ProposalImportHoldings, PortfolioID: "p1",
		Import: &domain.ImportProposal{ImportID: "i1", Recognized: 12},
	}
	got, _ := applyService(nil, nil, nil, nil).Apply(context.Background(), "u1", p)
	if len(got.Problems) == 0 {
		t.Fatalf("result = %+v", got)
	}
	if !strings.Contains(strings.Join(got.Problems, " "), "导入预览") {
		t.Fatalf("problems = %v", got.Problems)
	}
}

// 端口没接的能力要明说，不能静默地什么都不做然后回一句「已完成」。
func TestApplyRefusesWhenThePortIsNotWired(t *testing.T) {
	got, _ := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: []domain.Portfolio{richBook()}},
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	}).Apply(context.Background(), "u1", tradeProposal())
	if len(got.Problems) == 0 {
		t.Fatalf("result = %+v", got)
	}
}

// 归档账被抽屉挡在索引之外，但目标账本是客户端送来的——抽屉发的就是「用户正在看
// 哪本账」。所以拦在 apply 上才算拦住了。
func TestApplyRefusesToWriteIntoAnArchivedBook(t *testing.T) {
	at := assistantArchivedAt()
	trades := &spyTrades{}
	alerts := &spyAlerts{}
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: []domain.Portfolio{
			richBook(),
			{ID: "old", Name: "退役账户", ArchivedAt: &at},
		}},
		Trades:      trades,
		AlertWriter: alerts,
		Now:         func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})

	p := tradeProposal()
	p.PortfolioID = "old"
	p.Problems = nil // 客户端「清干净了」

	got, err := svc.Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "已归档") {
		t.Fatalf("problems = %v", got.Problems)
	}
	if trades.calls != 0 {
		t.Fatal("a trade was recorded into an archived book")
	}

	rule := domain.Proposal{
		Kind: domain.ProposalCreateAlert, PortfolioID: "old",
		Alert: &domain.AlertProposal{Rule: domain.AlertRule{
			Name: "回撤", PortfolioID: "old", Metric: domain.MetricPortfolioDrawdownPct,
			Comparator: domain.ComparatorGT, Threshold: 5, Severity: domain.SeverityWarning,
		}},
	}
	if got, _ := svc.Apply(context.Background(), "u1", rule); len(got.Problems) != 1 {
		t.Fatalf("problems = %v", got.Problems)
	}
	if len(alerts.created) != 0 {
		t.Fatal("a rule that can never fire was created on an archived book")
	}
}

// 加一行走的是同一个 Update，所以其余字段照样要带回去，而且新行的持有收益要算出来。
func TestApplyAddingARowAppendsItAndKeepsTheRest(t *testing.T) {
	books := &spyBookWriter{}
	amount, cost := 4000.0, 3800.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{
			{Code: "161725", Name: "招商中证白酒", Add: true, Amount: &amount, CostAmount: &cost},
		}},
	}
	got, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if books.calls != 1 {
		t.Fatalf("calls = %d", books.calls)
	}
	if books.gotCmd.Name != "主组合" || books.gotCmd.CashAmount != 500 {
		t.Fatalf("cmd dropped the rest of the book: %+v", books.gotCmd)
	}
	if len(books.gotCmd.Holdings) != len(richBook().Holdings)+1 {
		t.Fatalf("holdings = %+v", books.gotCmd.Holdings)
	}
	added := books.gotCmd.Holdings[len(books.gotCmd.Holdings)-1]
	if added.Code != "161725" || added.Name != "招商中证白酒" || added.Amount != 4000 {
		t.Fatalf("added row = %+v", added)
	}
	if added.HoldingGain != 200 {
		t.Fatalf("holding gain = %v, want 200", added.HoldingGain)
	}
	if !strings.Contains(got.Applied, "1") {
		t.Fatalf("applied = %q", got.Applied)
	}
}

// 一行同时改金额和成本，是一处改动而不是两处——「已改动 2 处持仓」会指向一行不存在的持仓。
func TestApplyCountsChangedRowsNotChangedFields(t *testing.T) {
	books := &spyBookWriter{}
	newAmount, newCost := 11000.0, 9500.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{
			{Code: "110022", Amount: &newAmount, CostAmount: &newCost},
		}},
	}
	got, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !strings.Contains(got.Applied, "1 处") {
		t.Fatalf("applied = %q, want one row", got.Applied)
	}
}

// 「这条告警已经有了」是用户能处理的事，不是服务器故障。走 problems 那条通道，卡片
// 留在原地并说明理由——回一个 5xx 会让它读起来像 app 出了 bug。
func TestApplySurfacesADuplicateRuleAsAProblemNotAFailure(t *testing.T) {
	alerts := &spyAlerts{err: ErrDuplicateAlertRule}
	svc := applyService(nil, nil, nil, alerts)
	p := domain.Proposal{
		Kind: domain.ProposalCreateAlert, PortfolioID: "p1",
		Alert: &domain.AlertProposal{Rule: domain.AlertRule{
			Name: "回撤", PortfolioID: "p1", Metric: domain.MetricPortfolioDrawdownPct,
			Comparator: domain.ComparatorGT, Threshold: 5, Severity: domain.SeverityWarning,
		}},
	}
	got, err := svc.Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply must not fail the request: %v", err)
	}
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "一模一样") {
		t.Fatalf("problems = %v", got.Problems)
	}
	if got.Applied != "" {
		t.Fatalf("applied = %q, want nothing written", got.Applied)
	}
}

// UpdateRule 收的是整条规则，所以必须读回来再改：只送改动的两个字段会把名称、渠道、
// 冷却和免打扰时段一起清空。
func TestApplyAlertPatchKeepsEverythingItDidNotChange(t *testing.T) {
	alerts := &spyAlerts{stored: domain.AlertRule{
		Name: "回撤提醒", PortfolioID: "p1", Metric: domain.MetricPortfolioDrawdownPct,
		Comparator: domain.ComparatorGT, Threshold: 5, Severity: domain.SeverityWarning,
		Channels: []string{"inapp", "email"}, CooldownMinutes: 30,
		QuietFrom: "23:00", QuietTo: "07:00", Enabled: true,
	}}
	off := false
	newThreshold := 3.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchAlert,
		AlertPatch: &domain.AlertPatchProposal{
			RuleID: "r1", RuleName: "回撤提醒", Enabled: &off, Threshold: &newThreshold,
		},
	}
	got, err := applyService(nil, nil, nil, alerts).Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(alerts.updated) != 1 {
		t.Fatalf("updated = %+v", alerts.updated)
	}
	wrote := alerts.updated[0]
	if wrote.Enabled || wrote.Threshold != 3 {
		t.Fatalf("the change did not land: %+v", wrote)
	}
	if wrote.Name != "回撤提醒" || wrote.CooldownMinutes != 30 || wrote.QuietFrom != "23:00" {
		t.Fatalf("the rest of the rule was blanked: %+v", wrote)
	}
	if len(wrote.Channels) != 2 {
		t.Fatalf("channels = %v", wrote.Channels)
	}
	// 说清楚改了什么，而不是一句「已保存」。
	if !strings.Contains(got.Applied, "已关闭") || !strings.Contains(got.Applied, "5 → 3") {
		t.Fatalf("applied = %q", got.Applied)
	}
}

// 卡片可能在抽屉里放了十分钟，期间规则已被别处改成同样的样子。这时报「已改」是在
// 宣称这次操作做了它没做的事。
func TestApplyAlertPatchSaysNothingChangedWhenItAlreadyMatches(t *testing.T) {
	alerts := &spyAlerts{stored: domain.AlertRule{
		Name: "回撤提醒", PortfolioID: "p1", Threshold: 5, Enabled: false,
	}}
	off := false
	p := domain.Proposal{
		Kind:       domain.ProposalPatchAlert,
		AlertPatch: &domain.AlertPatchProposal{RuleID: "r1", Enabled: &off},
	}
	got, err := applyService(nil, nil, nil, alerts).Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(got.Problems) != 1 {
		t.Fatalf("problems = %v", got.Problems)
	}
	if len(alerts.updated) != 0 {
		t.Fatal("wrote a rule that needed no change")
	}
}

// 规则在确认之前被删了：走 service 原错误，什么都不半写。
func TestApplyAlertPatchPropagatesAMissingRule(t *testing.T) {
	wanted := ErrAlertNotFound
	alerts := &spyAlerts{getErr: wanted}
	p := domain.Proposal{
		Kind:       domain.ProposalPatchAlert,
		AlertPatch: &domain.AlertPatchProposal{RuleID: "gone", Threshold: amountPtr(3)},
	}
	if _, err := applyService(nil, nil, nil, alerts).Apply(context.Background(), "u1", p); !errors.Is(err, wanted) {
		t.Fatalf("err = %v, want %v", err, wanted)
	}
	if len(alerts.updated) != 0 {
		t.Fatal("wrote something for a rule that is gone")
	}
}

func amountPtr(v float64) *float64 { return &v }
