package domain

import (
	"strings"
	"testing"
	"time"
)

func testNow() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) }

func bookWith(holdings ...Holding) Portfolio {
	return Portfolio{ID: "p1", Name: "主组合", Holdings: holdings}
}

func shares(v float64) *float64 { return &v }
func amount(v float64) *float64 { return &v }

// 信封必须自证一致：kind 说是流水，负载就得是流水。一个 kind 与负载不符的提案是
// 抽取器出了 bug，绝不能让它走到 apply。
func TestValidateProposalRejectsAKindWithoutItsPayload(t *testing.T) {
	problems := ValidateProposal(Proposal{Kind: ProposalAddTrade}, bookWith(), testNow())
	if len(problems) == 0 {
		t.Fatal("a trade proposal with no trade payload was accepted")
	}
	if !strings.Contains(strings.Join(problems, " "), "记一笔流水") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsTwoPayloads(t *testing.T) {
	p := Proposal{
		Kind:  ProposalAddTrade,
		Trade: &TradeProposal{Code: "110022", Side: TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000},
		Alert: &AlertProposal{},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("a proposal carrying two payloads was accepted")
	}
}

// 校验复用 domain 自己那套规则，并把它的原话放进 problems——助手不许编一句更好听
// 但不准的解释。
func TestValidateProposalUsesTheDomainsOwnTradeError(t *testing.T) {
	p := Proposal{
		Kind:  ProposalAddTrade,
		Trade: &TradeProposal{Code: "110022", Side: TradeSideBuy, TradeDate: "2026-08-19", Amount: 0},
	}
	problems := ValidateProposal(p, bookWith(), testNow())
	if len(problems) != 1 {
		t.Fatalf("problems = %v", problems)
	}
	// NormalizeTrade 对金额为 0 的原话里有「金额」。
	if !strings.Contains(problems[0], "金额") {
		t.Fatalf("problem %q does not carry the domain's wording", problems[0])
	}
}

func TestValidateProposalAcceptsAGoodTrade(t *testing.T) {
	p := Proposal{
		Kind: ProposalAddTrade,
		Trade: &TradeProposal{
			Code: "110022", Name: "易方达消费", Side: TradeSideBuy,
			TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500), Fee: 1.5,
		},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// 改持仓只能改这本账里真有的行。改一个不存在的代码，要么是模型读错了账本，要么是
// 它把「加一行」说成了「改一行」——两种都得让人看见。
func TestValidateProposalRejectsAPatchForACodeTheBookDoesNotHold(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "005827", Amount: amount(4000)}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "005827") {
		t.Fatalf("problems = %v", problems)
	}
}

// 同一个代码在持仓表里可能占多行，而按代码改会同时命中两行——和 MarkToMarket 里
// 那个让整本账翻倍的 bug 是同一个形状，所以这里直接拒。
func TestValidateProposalRejectsAPatchOnADuplicatedCode(t *testing.T) {
	book := bookWith(
		Holding{Code: "110022", Amount: 6000},
		Holding{Code: "110022", Amount: 4000},
	)
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(11000)}}},
	}
	problems := ValidateProposal(p, book, testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "多行") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsANegativeAmount(t *testing.T) {
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(-1)}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) == 0 {
		t.Fatal("a negative amount was accepted")
	}
}

// 一个什么都不改的 patch 是抽取器空转，不该让用户去点一个没有效果的确认。
func TestValidateProposalRejectsAnEmptyPatch(t *testing.T) {
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022"}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) == 0 {
		t.Fatal("a patch that changes nothing was accepted")
	}
}

func TestValidateProposalUsesTheDomainsOwnAlertError(t *testing.T) {
	p := Proposal{Kind: ProposalCreateAlert, Alert: &AlertProposal{Rule: AlertRule{PortfolioID: "p1"}}}
	problems := ValidateProposal(p, bookWith(), testNow())
	if len(problems) == 0 || !strings.Contains(problems[0], "规则名称") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsAnEmptyWatchlistAdd(t *testing.T) {
	p := Proposal{Kind: ProposalWatchlistAdd, Watchlist: &WatchlistProposal{Name: "候选池"}}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("a watchlist proposal with no items was accepted")
	}
}

func TestValidateProposalAcceptsAWatchlistAdd(t *testing.T) {
	p := Proposal{
		Kind:      ProposalWatchlistAdd,
		Watchlist: &WatchlistProposal{Name: "候选池", Items: []WatchlistItem{{Code: "600519"}}},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// 导入提案只是一条深链，没有可编辑的钱，所以它唯一要校验的是那个 id 在不在。
func TestValidateProposalRejectsAnImportWithoutAnID(t *testing.T) {
	p := Proposal{Kind: ProposalImportHoldings, Import: &ImportProposal{Recognized: 12}}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("an import proposal with no import id was accepted")
	}
}

func TestValidateProposalRejectsAnUnknownKind(t *testing.T) {
	if problems := ValidateProposal(Proposal{Kind: "delete_everything"}, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("an unknown kind was accepted")
	}
}

func retiredBook(holdings ...Holding) Portfolio {
	at := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	return Portfolio{ID: "old", Name: "退役账户", Holdings: holdings, ArchivedAt: &at}
}

// 归档的账退出了每一处「现在持有」的统计、它的告警永不触发、它的定时任务被跳过。
// 往里写等于把钱记到一个没有任何页面会报出来的地方。
func TestValidateProposalRefusesToWriteIntoAnArchivedBook(t *testing.T) {
	trade := Proposal{
		Kind:        ProposalAddTrade,
		PortfolioID: "old",
		Trade: &TradeProposal{
			Code: "110022", Side: TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
		},
	}
	problems := ValidateProposal(trade, retiredBook(), testNow())
	if len(problems) != 1 {
		t.Fatalf("problems = %v", problems)
	}
	if !strings.Contains(problems[0], "已归档") || !strings.Contains(problems[0], "取消归档") {
		t.Fatalf("拒绝的理由要说清楚是哪本账、以及怎么办：%v", problems)
	}

	patch := Proposal{
		Kind:        ProposalPatchHoldings,
		PortfolioID: "old",
		Holdings:    &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(4000)}}},
	}
	if problems := ValidateProposal(patch, retiredBook(Holding{Code: "110022", Amount: 10000}), testNow()); len(problems) != 1 {
		t.Fatalf("改持仓也要拒：%v", problems)
	}

	alert := Proposal{
		Kind:        ProposalCreateAlert,
		PortfolioID: "old",
		Alert: &AlertProposal{Rule: AlertRule{
			Name: "回撤", PortfolioID: "old", Metric: MetricPortfolioDrawdownPct,
			Comparator: ComparatorGT, Threshold: 5, Severity: SeverityWarning,
		}},
	}
	// 挂在归档账上的规则读起来是「已启用」却永远不会响——这条路第十一批就点名过。
	if problems := ValidateProposal(alert, retiredBook(), testNow()); len(problems) != 1 {
		t.Fatalf("建告警也要拒：%v", problems)
	}
}

// 观察名单是账户级的，和某一本账无关，所以不受这条规矩影响。
func TestValidateProposalStillAllowsAWatchlistAddAlongsideAnArchivedBook(t *testing.T) {
	p := Proposal{
		Kind:        ProposalWatchlistAdd,
		PortfolioID: "old",
		Watchlist:   &WatchlistProposal{Name: "候选池", Items: []WatchlistItem{{Code: "600519"}}},
	}
	if problems := ValidateProposal(p, retiredBook(), testNow()); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// 「把 005827 加进主组合，4000」以前只能得到「这个组合里没有它，改不了」——加一行是
// 最常见的动作之一，而助手一条路都没有。
func TestValidateProposalAcceptsAddingARowTheBookDoesNotHold(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{
			{Code: "005827", Add: true, Amount: amount(4000), CostAmount: amount(3800)},
		}},
	}
	if problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow()); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// 已经持有还说「加」，多半是把「改成」说成了「加」。建成第二行会让同一个代码占两行，
// 而那正是 MarkToMarket 与摊销都过不去的形状。
func TestValidateProposalRejectsAddingACodeAlreadyHeld(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{
			{Code: "110022", Add: true, Amount: amount(4000)},
		}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "已经在持仓里") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsAnAddWithoutAnAmount(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "005827", Add: true}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "金额") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsAnAddThatIsAlsoARemoval(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{
			{Code: "005827", Add: true, Remove: true},
		}},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) != 1 {
		t.Fatalf("problems = %v", problems)
	}
}

// 金额 0 会被 NormalizeHolding 拒掉，所以卡片上就得说出来——原先卡片显示可确认，
// 点下去才在写入时报错。清空一行的正确说法是删除。
func TestValidateProposalRejectsAZeroAmount(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(0)}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "删除") {
		t.Fatalf("problems = %v", problems)
	}
}

// 没选组合时，逐行「这个组合里没有 X」是一句假话——它把一个还没问的问题说成了
// 关于持仓的事实。
func TestValidateProposalSaysNoBookChosenInsteadOfBlamingTheRows(t *testing.T) {
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(4000)}}},
	}
	problems := ValidateProposal(p, Portfolio{}, testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "哪个组合") {
		t.Fatalf("problems = %v", problems)
	}
}

// 同一个代码来两条改动，谁说了算没有答案——patchBook 是按代码建索引的，后一条会
// 静默盖掉前一条。
func TestValidateProposalRejectsTwoPatchesForTheSameCode(t *testing.T) {
	p := Proposal{
		Kind: ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{
			{Code: "110022", Amount: amount(4000)},
			{Code: "110022", Remove: true},
		}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) == 0 || !strings.Contains(strings.Join(problems, " "), "两条") {
		t.Fatalf("problems = %v", problems)
	}
}
