package application

import (
	"context"
	"errors"
	"fmt"
	"math"

	"market-backend/internal/domain"
)

// AssistantTrades records one ledger row (TradeService).
type AssistantTrades interface {
	Create(ctx context.Context, userID, portfolioID string, cmd TradeCommand) (string, error)
}

// AssistantBookWriter writes a whole book (PortfolioManagementService).
type AssistantBookWriter interface {
	Update(ctx context.Context, userID, id string, cmd UpdatePortfolioCommand) error
}

// AssistantWatchlistWriter reads and writes watchlists (WatchlistService).
type AssistantWatchlistWriter interface {
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
	Create(ctx context.Context, userID string, cmd WatchlistCommand) (string, error)
	Update(ctx context.Context, userID, id string, cmd WatchlistCommand) error
}

// AssistantAlertWriter creates a rule (AlertService).
type AssistantAlertWriter interface {
	CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error)
}

// AssistantApplyResult is what an apply did, or why it did nothing.
type AssistantApplyResult struct {
	Applied string `json:"applied,omitempty"`
	// Problems means nothing was written. The proposal comes back from a client that
	// could have edited it, so this is where a bad edit is caught.
	Problems []string `json:"problems,omitempty"`
}

// Apply performs one confirmed proposal.
//
// It revalidates first. The client echoes the proposal back and may legitimately have
// edited a figure in it — which is the point, a slightly wrong extraction should not
// send anyone back to a form — so nothing it sends can be trusted, including the
// absence of problems.
//
// Every write goes through the service a form calls. The assistant therefore has no
// write path of its own and cannot bypass a guard those services carry;
// assistant_scope_test.go keeps that true.
func (s *AssistantService) Apply(
	ctx context.Context, userID string, p domain.Proposal,
) (AssistantApplyResult, error) {
	if p.Kind == domain.ProposalImportHoldings {
		return AssistantApplyResult{Problems: []string{
			"截图导入要在导入预览页确认基金匹配，这里不能直接写入",
		}}, nil
	}

	book := s.book(ctx, userID, p.PortfolioID)
	if problems := domain.ValidateProposal(p, book, s.now()); len(problems) > 0 {
		return AssistantApplyResult{Problems: problems}, nil
	}

	switch p.Kind {
	case domain.ProposalAddTrade:
		if p.PortfolioID == "" {
			return AssistantApplyResult{Problems: []string{"还没有选择要记到哪个组合"}}, nil
		}
		if s.trades == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用交易流水"}}, nil
		}
		if _, err := s.trades.Create(ctx, userID, p.PortfolioID, TradeCommand{
			Code: p.Trade.Code, Name: p.Trade.Name, Side: p.Trade.Side,
			TradeDate: p.Trade.TradeDate, Amount: p.Trade.Amount,
			Shares: p.Trade.Shares, Fee: p.Trade.Fee, Note: p.Trade.Note,
			// The card already showed the duplicate warning and the user pressed
			// confirm anyway. Asking again here would be the service second-guessing
			// an answer it just received.
			AllowDuplicate: true,
		}); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: fmt.Sprintf("已记一笔流水：%s %s %.2f",
			p.Trade.TradeDate, p.Trade.Side.Label(), p.Trade.Amount)}, nil

	case domain.ProposalPatchHoldings:
		if p.PortfolioID == "" {
			return AssistantApplyResult{Problems: []string{"还没有选择要改哪个组合"}}, nil
		}
		if s.bookWriter == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用组合编辑"}}, nil
		}
		cmd, changed := patchBook(book, *p.Holdings)
		if changed == 0 {
			return AssistantApplyResult{Problems: []string{"这条提案没有改到任何东西"}}, nil
		}
		if err := s.bookWriter.Update(ctx, userID, p.PortfolioID, cmd); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: fmt.Sprintf("已改动 %d 处持仓", changed)}, nil

	case domain.ProposalWatchlistAdd:
		if s.watchlistWriter == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用观察名单"}}, nil
		}
		return s.applyWatchlist(ctx, userID, *p.Watchlist)

	case domain.ProposalCreateAlert:
		if p.PortfolioID == "" {
			return AssistantApplyResult{Problems: []string{"还没有选择这条告警属于哪个组合"}}, nil
		}
		if s.alertWriter == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用告警"}}, nil
		}
		rule := p.Alert.Rule
		rule.PortfolioID = p.PortfolioID
		if _, err := s.alertWriter.CreateRule(ctx, userID, rule); err != nil {
			// 「there is already one of these」 is something the user can act on, not
			// a server fault. Through the problems channel the card stays put with the
			// reason on it; an error would surface as a 5xx and read like a bug in the
			// app.
			if errors.Is(err, ErrDuplicateAlertRule) {
				return AssistantApplyResult{Problems: []string{err.Error()}}, nil
			}
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: "已建告警：" + rule.Name}, nil
	}
	return AssistantApplyResult{Problems: []string{
		fmt.Sprintf("不认识的提案类型 %q", p.Kind),
	}}, nil
}

// patchBook applies the row changes to a copy of the book and returns the whole
// command.
//
// The whole book, because Update takes the whole book: sending only the changed rows
// would wipe the name, the description, the cash and the risk profile. 持有收益 is
// recomputed for any row whose amount moved, because it is 金额 − 成本 everywhere
// else and two disagreeing numbers on one row is worse than a stale one.
func patchBook(book domain.Portfolio, proposal domain.HoldingsProposal) (UpdatePortfolioCommand, int) {
	byCode := map[string]domain.HoldingPatch{}
	for _, patch := range proposal.Patches {
		byCode[domain.NormalizeCode(patch.Code)] = patch
	}

	changed := 0
	holdings := make([]domain.Holding, 0, len(book.Holdings)+len(proposal.Patches))
	for _, holding := range book.Holdings {
		patch, found := byCode[domain.NormalizeCode(holding.Code)]
		if !found || patch.Add {
			holdings = append(holdings, holding)
			continue
		}
		if patch.Remove {
			changed++
			continue
		}
		// Counted per row, not per field: one row with both a new amount and a new
		// cost is one change, and 「已改动 2 处持仓」 would name a row that does not
		// exist.
		changed++
		if patch.Amount != nil {
			holding.Amount = *patch.Amount
		}
		if patch.CostAmount != nil {
			holding.CostAmount = *patch.CostAmount
		}
		if holding.CostAmount > 0 {
			// Only where a cost exists: a gain against a zero cost would report the
			// whole position as profit.
			holding.HoldingGain = math.Round((holding.Amount-holding.CostAmount)*100) / 100
		}
		holdings = append(holdings, holding)
	}

	// New rows go on the end, in the order the sentence named them. Validation has
	// already refused an add for a code the book holds, so nothing here can produce
	// a second row for one code.
	for _, patch := range proposal.Patches {
		if !patch.Add || patch.Amount == nil {
			continue
		}
		row := domain.Holding{
			Code: domain.NormalizeCode(patch.Code), Name: patch.Name, Amount: *patch.Amount,
		}
		if patch.CostAmount != nil {
			row.CostAmount = *patch.CostAmount
			row.HoldingGain = math.Round((row.Amount-row.CostAmount)*100) / 100
		}
		holdings = append(holdings, row)
		changed++
	}

	cash := book.CashAmount
	if proposal.CashAmount != nil {
		cash = *proposal.CashAmount
		changed++
	}
	return UpdatePortfolioCommand{
		Name:        book.Name,
		Description: book.Description,
		CashAmount:  cash,
		RiskProfile: book.RiskProfile,
		Holdings:    holdings,
	}, changed
}

// applyWatchlist appends to a list of that name, or creates one.
//
// Appending rather than replacing: the proposal carries what the turn asked to add,
// not the list as it should end up, and replacing would silently drop everything the
// user put there earlier.
func (s *AssistantService) applyWatchlist(
	ctx context.Context, userID string, proposal domain.WatchlistProposal,
) (AssistantApplyResult, error) {
	lists, err := s.watchlistWriter.List(ctx, userID)
	if err != nil {
		return AssistantApplyResult{}, err
	}
	for _, list := range lists {
		if list.Name != proposal.Name {
			continue
		}
		held := map[string]bool{}
		for _, item := range list.Items {
			held[domain.NormalizeCode(item.Code)] = true
		}
		items := append([]domain.WatchlistItem{}, list.Items...)
		added := 0
		for _, item := range proposal.Items {
			if held[domain.NormalizeCode(item.Code)] {
				continue
			}
			items = append(items, item)
			added++
		}
		if added == 0 {
			return AssistantApplyResult{Problems: []string{"这些标的已经在名单里了"}}, nil
		}
		if err := s.watchlistWriter.Update(ctx, userID, list.ID, WatchlistCommand{
			Name: list.Name, Items: items,
		}); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: fmt.Sprintf("已加入「%s」%d 个标的", list.Name, added)}, nil
	}
	if _, err := s.watchlistWriter.Create(ctx, userID, WatchlistCommand{
		Name: proposal.Name, Items: proposal.Items,
	}); err != nil {
		return AssistantApplyResult{}, err
	}
	return AssistantApplyResult{Applied: fmt.Sprintf("已新建观察名单「%s」，含 %d 个标的",
		proposal.Name, len(proposal.Items))}, nil
}
