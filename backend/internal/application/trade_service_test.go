package application

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeTradeStore struct {
	trades  map[string]domain.Trade
	order   []string
	seq     int
	count   int
	created []domain.Trade
	err     error
}

func newFakeTradeStore() *fakeTradeStore {
	return &fakeTradeStore{trades: map[string]domain.Trade{}}
}

func (f *fakeTradeStore) Create(_ context.Context, _ string, trade domain.Trade) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.seq++
	id := string(rune('a' + f.seq))
	trade.ID = id
	// Every row gets the SAME stamp, which is what a bulk import looks like at
	// millisecond resolution. That leaves the slice order as the only evidence of
	// which came first, so the service's chronological() is doing real work here
	// rather than being masked by distinct timestamps.
	trade.CreatedAt = time.Unix(1700000000, 0).UTC()
	f.trades[id] = trade
	f.order = append(f.order, id)
	f.created = append(f.created, trade)
	return id, nil
}

func (f *fakeTradeStore) Get(_ context.Context, _ string, id string) (domain.Trade, error) {
	trade, ok := f.trades[id]
	if !ok {
		return domain.Trade{}, repository.ErrNotFound
	}
	return trade, nil
}

func (f *fakeTradeStore) ListByPortfolio(_ context.Context, _ string, portfolioID string) ([]domain.Trade, error) {
	if f.err != nil {
		return nil, f.err
	}
	// Insertion order, then reversed: the real repository answers newest first, and
	// iterating the map instead would randomize the order this test is about.
	out := []domain.Trade{}
	for i := len(f.order) - 1; i >= 0; i-- {
		trade, ok := f.trades[f.order[i]]
		if ok && trade.PortfolioID == portfolioID {
			out = append(out, trade)
		}
	}
	return out, nil
}

// seed installs a ledger directly, in the order given, for the cases that care
// about what a whole account's book looks like rather than how it was built.
func (f *fakeTradeStore) seed(trades []domain.Trade) {
	for _, trade := range trades {
		f.trades[trade.ID] = trade
		f.order = append(f.order, trade.ID)
	}
}

// ListByUser answers oldest first, like the repository does.
func (f *fakeTradeStore) ListByUser(_ context.Context, _ string) ([]domain.Trade, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := []domain.Trade{}
	for _, id := range f.order {
		if trade, ok := f.trades[id]; ok {
			out = append(out, trade)
		}
	}
	return out, nil
}

func (f *fakeTradeStore) CountByPortfolio(_ context.Context, _ string, _ string) (int, error) {
	return f.count, nil
}

func (f *fakeTradeStore) Update(_ context.Context, _ string, trade domain.Trade) error {
	if _, ok := f.trades[trade.ID]; !ok {
		return repository.ErrNotFound
	}
	existing := f.trades[trade.ID]
	trade.CreatedAt = existing.CreatedAt
	f.trades[trade.ID] = trade
	return nil
}

func (f *fakeTradeStore) Delete(_ context.Context, _ string, id string) error {
	if _, ok := f.trades[id]; !ok {
		return repository.ErrNotFound
	}
	delete(f.trades, id)
	return nil
}

type fakeTradePortfolios struct {
	owned     map[string]domain.Portfolio
	updated   []domain.Portfolio
	updateErr error
}

func (f *fakeTradePortfolios) Get(_ context.Context, _ string, id string) (domain.Portfolio, error) {
	p, ok := f.owned[id]
	if !ok {
		return domain.Portfolio{}, repository.ErrNotFound
	}
	return p, nil
}

func (f *fakeTradePortfolios) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	out := make([]domain.Portfolio, 0, len(f.owned))
	for _, p := range f.owned {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func tradeServiceFixture() (*TradeService, *fakeTradeStore) {
	store := newFakeTradeStore()
	portfolios := &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "组合", Holdings: []domain.Holding{{Code: "005827", Amount: 1000}}},
	}}
	return NewTradeService(store, portfolios), store
}

func aTradeCommand() TradeCommand {
	return TradeCommand{
		Code:      "005827",
		Name:      "易方达蓝筹",
		Side:      domain.TradeSideBuy,
		TradeDate: "2026-07-01",
		Amount:    1000,
	}
}

func TestTradeServiceCreateValidatesThroughTheDomain(t *testing.T) {
	svc, _ := tradeServiceFixture()
	cmd := aTradeCommand()
	cmd.Amount = 0
	_, err := svc.Create(context.Background(), "u1", "p1", cmd)
	if !errors.Is(err, domain.ErrInvalidTrade) {
		t.Fatalf("expected ErrInvalidTrade, got %v", err)
	}
}

func TestTradeServiceCreateNormalizesBeforeStoring(t *testing.T) {
	svc, store := tradeServiceFixture()
	cmd := aTradeCommand()
	cmd.Code = " 600519.sh "
	if _, err := svc.Create(context.Background(), "u1", "p1", cmd); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if store.created[0].Code != "600519.SH" {
		t.Fatalf("expected a normalized code in the store, got %q", store.created[0].Code)
	}
	if store.created[0].PortfolioID != "p1" {
		t.Fatalf("expected the portfolio from the path, got %q", store.created[0].PortfolioID)
	}
}

// Without this check a caller could file trades against somebody else's portfolio
// id: the row would carry the caller's user_id, so it would never show up in
// either account's ledger while still counting against the foreign portfolio.
func TestTradeServiceRefusesAPortfolioTheCallerDoesNotOwn(t *testing.T) {
	svc, _ := tradeServiceFixture()
	_, err := svc.Create(context.Background(), "u1", "someone-elses", aTradeCommand())
	if !errors.Is(err, ErrPortfolioNotFound) {
		t.Fatalf("expected ErrPortfolioNotFound, got %v", err)
	}
	if _, err := svc.List(context.Background(), "u1", "someone-elses"); !errors.Is(err, ErrPortfolioNotFound) {
		t.Fatalf("expected List to refuse too, got %v", err)
	}
}

func TestTradeServiceEnforcesTheLedgerCap(t *testing.T) {
	svc, store := tradeServiceFixture()
	store.count = domain.MaxPortfolioTrades
	_, err := svc.Create(context.Background(), "u1", "p1", aTradeCommand())
	if !errors.Is(err, domain.ErrInvalidTrade) {
		t.Fatalf("expected the cap to be reported as invalid input, got %v", err)
	}
}

func TestTradeServiceListReturnsTradesAndDerivedBasis(t *testing.T) {
	svc, _ := tradeServiceFixture()
	ctx := context.Background()
	first := aTradeCommand()
	first.Amount = 1000
	first.Fee = 2
	if _, err := svc.Create(ctx, "u1", "p1", first); err != nil {
		t.Fatalf("Create: %v", err)
	}
	dividend := aTradeCommand()
	dividend.Side = domain.TradeSideDividend
	dividend.TradeDate = "2026-07-20"
	dividend.Amount = 15
	if _, err := svc.Create(ctx, "u1", "p1", dividend); err != nil {
		t.Fatalf("Create: %v", err)
	}

	view, err := svc.List(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(view.Trades) != 2 {
		t.Fatalf("expected 2 trades, got %d", len(view.Trades))
	}
	if len(view.Basis.ByCode) != 1 {
		t.Fatalf("expected one code in the basis, got %d", len(view.Basis.ByCode))
	}
	code := view.Basis.ByCode[0]
	if code.RemainingCost == nil || *code.RemainingCost != 1002 {
		t.Fatalf("expected cost 1002, got %v", code.RemainingCost)
	}
	if code.RealizedPnL == nil || *code.RealizedPnL != 15 {
		t.Fatalf("expected realized 15, got %v", code.RealizedPnL)
	}
}

// The basis derivation depends on chronological order for same-day rows, and the
// repository hands the ledger back newest first for display. Passing that order
// straight through would amortize a same-day sale before its buy.
func TestTradeServiceDerivesBasisInChronologicalOrder(t *testing.T) {
	svc, _ := tradeServiceFixture()
	ctx := context.Background()
	shares := 1000.0
	buy := aTradeCommand()
	buy.Amount = 1000
	buy.Shares = &shares
	if _, err := svc.Create(ctx, "u1", "p1", buy); err != nil {
		t.Fatalf("Create: %v", err)
	}
	half := 500.0
	sell := aTradeCommand()
	sell.Side = domain.TradeSideSell
	sell.Amount = 600
	sell.Shares = &half
	if _, err := svc.Create(ctx, "u1", "p1", sell); err != nil {
		t.Fatalf("Create: %v", err)
	}

	view, err := svc.List(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	code := view.Basis.ByCode[0]
	if code.Unknown != "" {
		t.Fatalf("a buy followed by a same-day sell must be amortizable, got %q", code.Unknown)
	}
	if code.RemainingCost == nil || *code.RemainingCost != 500 {
		t.Fatalf("expected 500 remaining cost, got %v", code.RemainingCost)
	}
	if code.RealizedPnL == nil || *code.RealizedPnL != 100 {
		t.Fatalf("expected 100 realized, got %v", code.RealizedPnL)
	}
}

func TestTradeServiceUpdateKeepsTheRowInItsPortfolio(t *testing.T) {
	svc, store := tradeServiceFixture()
	ctx := context.Background()
	id, err := svc.Create(ctx, "u1", "p1", aTradeCommand())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	edited := aTradeCommand()
	edited.Amount = 2500
	edited.Side = domain.TradeSideSell
	if err := svc.Update(ctx, "u1", id, edited); err != nil {
		t.Fatalf("Update: %v", err)
	}
	stored := store.trades[id]
	if stored.Amount != 2500 || stored.Side != domain.TradeSideSell {
		t.Fatalf("unexpected stored row: %+v", stored)
	}
	if stored.PortfolioID != "p1" {
		t.Fatalf("update must not move the row out of its portfolio, got %q", stored.PortfolioID)
	}
	if stored.ID != id {
		t.Fatalf("expected the id preserved, got %q", stored.ID)
	}
}

func TestTradeServiceUpdateAndDeleteReportMissingRows(t *testing.T) {
	svc, _ := tradeServiceFixture()
	ctx := context.Background()
	if err := svc.Update(ctx, "u1", "nope", aTradeCommand()); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := svc.Delete(ctx, "u1", "nope"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestTradeServiceUpdateStillValidates(t *testing.T) {
	svc, _ := tradeServiceFixture()
	ctx := context.Background()
	id, _ := svc.Create(ctx, "u1", "p1", aTradeCommand())
	bad := aTradeCommand()
	bad.TradeDate = "not-a-date"
	if err := svc.Update(ctx, "u1", id, bad); !errors.Is(err, domain.ErrInvalidTrade) {
		t.Fatalf("expected ErrInvalidTrade, got %v", err)
	}
}

func TestTradeServiceDeleteRemovesTheRow(t *testing.T) {
	svc, store := tradeServiceFixture()
	ctx := context.Background()
	id, _ := svc.Create(ctx, "u1", "p1", aTradeCommand())
	if err := svc.Delete(ctx, "u1", id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := store.trades[id]; ok {
		t.Fatal("expected the row gone")
	}
}

// An empty ledger is a legitimate state with a legitimate answer, not an error:
// the tab has to render before the first trade is recorded.
func TestTradeServiceListOnAnEmptyLedger(t *testing.T) {
	svc, _ := tradeServiceFixture()
	view, err := svc.List(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(view.Trades) != 0 || len(view.Basis.ByCode) != 0 {
		t.Fatalf("expected an empty view, got %+v", view)
	}
}

// --- ApplyCostBasis ---

func (f *fakeTradePortfolios) Update(_ context.Context, _ string, p domain.Portfolio) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updated = append(f.updated, p)
	f.owned[p.ID] = p
	return nil
}

func applyFixture(holdings []domain.Holding) (*TradeService, *fakeTradeStore, *fakeTradePortfolios) {
	store := newFakeTradeStore()
	portfolios := &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "组合", Holdings: holdings},
	}}
	return NewTradeService(store, portfolios), store, portfolios
}

// The payoff of the whole ledger: the 成本 field stops being something the user
// has to remember to keep current.
func TestApplyCostBasisWritesDerivedCostOntoHoldings(t *testing.T) {
	svc, _, portfolios := applyFixture([]domain.Holding{{Code: "005827", Amount: 1200, CostAmount: 999}})
	ctx := context.Background()
	buy := aTradeCommand()
	buy.Amount = 1000
	buy.Fee = 2
	if _, err := svc.Create(ctx, "u1", "p1", buy); err != nil {
		t.Fatalf("Create: %v", err)
	}

	result, err := svc.ApplyCostBasis(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if result.Applied != 1 {
		t.Fatalf("expected 1 holding updated, got %d", result.Applied)
	}
	if len(portfolios.updated) != 1 {
		t.Fatalf("expected one portfolio write, got %d", len(portfolios.updated))
	}
	holding := portfolios.updated[0].Holdings[0]
	if holding.CostAmount != 1002 {
		t.Fatalf("expected cost 1002 (amount + fee), got %v", holding.CostAmount)
	}
	// 持有收益 is 金额 − 成本 throughout the app; leaving the old value would make the
	// two disagree on the same row.
	if holding.HoldingGain != 198 {
		t.Fatalf("expected gain 1200-1002 = 198, got %v", holding.HoldingGain)
	}
}

// A holding with no ledger rows keeps whatever cost the user typed. Zeroing it
// would destroy hand-entered data on the way to "improving" it.
func TestApplyCostBasisLeavesHoldingsWithNoLedgerAlone(t *testing.T) {
	svc, _, portfolios := applyFixture([]domain.Holding{
		{Code: "005827", Amount: 1200},
		{Code: "110022", Amount: 800, CostAmount: 750, HoldingGain: 50},
	})
	ctx := context.Background()
	if _, err := svc.Create(ctx, "u1", "p1", aTradeCommand()); err != nil {
		t.Fatalf("Create: %v", err)
	}
	result, err := svc.ApplyCostBasis(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if result.Applied != 1 {
		t.Fatalf("expected 1 applied, got %d", result.Applied)
	}
	untouched := portfolios.updated[0].Holdings[1]
	if untouched.CostAmount != 750 || untouched.HoldingGain != 50 {
		t.Fatalf("expected the un-ledgered holding untouched, got %+v", untouched)
	}
	if len(result.NoLedger) != 1 || result.NoLedger[0] != "110022" {
		t.Fatalf("expected 110022 reported as having no ledger, got %v", result.NoLedger)
	}
}

// A code whose basis could not be derived must not fall back to any number. The
// caller gets told which ones and why.
func TestApplyCostBasisSkipsCodesItCannotDerive(t *testing.T) {
	svc, _, portfolios := applyFixture([]domain.Holding{{Code: "005827", Amount: 500, CostAmount: 42}})
	ctx := context.Background()
	shares := 1000.0
	buy := aTradeCommand()
	buy.Shares = &shares
	if _, err := svc.Create(ctx, "u1", "p1", buy); err != nil {
		t.Fatalf("Create: %v", err)
	}
	sell := aTradeCommand()
	sell.Side = domain.TradeSideSell
	sell.TradeDate = "2026-07-10"
	sell.Amount = 600
	sell.Shares = nil
	if _, err := svc.Create(ctx, "u1", "p1", sell); err != nil {
		t.Fatalf("Create: %v", err)
	}

	result, err := svc.ApplyCostBasis(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if result.Applied != 0 {
		t.Fatalf("expected nothing applied, got %d", result.Applied)
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Code != "005827" || result.Skipped[0].Reason == "" {
		t.Fatalf("expected a skipped code with a reason, got %+v", result.Skipped)
	}
	// Nothing to write means no write at all, so the portfolio's updated_at does
	// not move for an operation that changed nothing.
	if len(portfolios.updated) != 0 {
		t.Fatalf("expected no portfolio write, got %d", len(portfolios.updated))
	}
}

// The ledger knowing about a code the portfolio does not hold is worth saying out
// loud: either a holding was never added, or the position was closed.
func TestApplyCostBasisReportsLedgerCodesMissingFromHoldings(t *testing.T) {
	svc, _, _ := applyFixture([]domain.Holding{{Code: "005827", Amount: 1200}})
	ctx := context.Background()
	if _, err := svc.Create(ctx, "u1", "p1", aTradeCommand()); err != nil {
		t.Fatalf("Create: %v", err)
	}
	other := aTradeCommand()
	other.Code = "110022"
	if _, err := svc.Create(ctx, "u1", "p1", other); err != nil {
		t.Fatalf("Create: %v", err)
	}
	result, err := svc.ApplyCostBasis(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if len(result.NotHeld) != 1 || result.NotHeld[0] != "110022" {
		t.Fatalf("expected 110022 reported as not held, got %v", result.NotHeld)
	}
}

// A closed position (sold out, cost 0) is not something to write back: it would
// set a live holding's cost to zero and report an infinite gain.
func TestApplyCostBasisIgnoresClosedPositions(t *testing.T) {
	svc, _, portfolios := applyFixture([]domain.Holding{{Code: "005827", Amount: 1200, CostAmount: 1000}})
	ctx := context.Background()
	shares := 1000.0
	buy := aTradeCommand()
	buy.Shares = &shares
	if _, err := svc.Create(ctx, "u1", "p1", buy); err != nil {
		t.Fatalf("Create: %v", err)
	}
	sell := aTradeCommand()
	sell.Side = domain.TradeSideSell
	sell.TradeDate = "2026-07-10"
	sell.Amount = 1300
	sell.Shares = &shares
	if _, err := svc.Create(ctx, "u1", "p1", sell); err != nil {
		t.Fatalf("Create: %v", err)
	}

	result, err := svc.ApplyCostBasis(ctx, "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if result.Applied != 0 {
		t.Fatalf("expected nothing applied for a closed position, got %d", result.Applied)
	}
	if len(portfolios.updated) != 0 {
		t.Fatalf("expected no write, got %d", len(portfolios.updated))
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Code != "005827" {
		t.Fatalf("expected the closed code reported, got %+v", result.Skipped)
	}
}

func TestApplyCostBasisRefusesAForeignPortfolio(t *testing.T) {
	svc, _, _ := applyFixture(nil)
	if _, err := svc.ApplyCostBasis(context.Background(), "u1", "nope"); !errors.Is(err, ErrPortfolioNotFound) {
		t.Fatalf("expected ErrPortfolioNotFound, got %v", err)
	}
}

// CSV 导入一直会提醒重复行，理由写在它自己的注释里：重复提交是最容易犯的错，而
// 翻倍之后的账本内部完全自洽。同一个表单点两次同样容易，而这条路一直没有任何拦阻。
func TestCreateRefusesARowTheLedgerAlreadyHas(t *testing.T) {
	service, store := tradeServiceFixture()
	cmd := aTradeCommand()
	if _, err := service.Create(context.Background(), "u1", "p1", cmd); err != nil {
		t.Fatalf("first Create: %v", err)
	}

	_, err := service.Create(context.Background(), "u1", "p1", cmd)
	if !errors.Is(err, ErrDuplicateTrade) {
		t.Fatalf("second Create: %v, want ErrDuplicateTrade", err)
	}
	if len(store.created) != 1 {
		t.Fatalf("wrote %d rows, want the duplicate refused", len(store.created))
	}
}

// 拦阻必须能被越过：同一天同一金额买两笔是合法的，只是要说一声。
func TestCreateAcceptsADuplicateWhenTheCallerSaysSo(t *testing.T) {
	service, store := tradeServiceFixture()
	cmd := aTradeCommand()
	if _, err := service.Create(context.Background(), "u1", "p1", cmd); err != nil {
		t.Fatalf("first Create: %v", err)
	}

	cmd.AllowDuplicate = true
	if _, err := service.Create(context.Background(), "u1", "p1", cmd); err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if len(store.created) != 2 {
		t.Fatalf("wrote %d rows, want both", len(store.created))
	}
}

// 差一个字段就不是同一笔，不能拦。
func TestCreateDoesNotRefuseADifferentRow(t *testing.T) {
	service, _ := tradeServiceFixture()
	cmd := aTradeCommand()
	if _, err := service.Create(context.Background(), "u1", "p1", cmd); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	cmd.Amount += 1
	if _, err := service.Create(context.Background(), "u1", "p1", cmd); err != nil {
		t.Fatalf("a different amount was refused: %v", err)
	}
}

// 改一行不能被它自己拦住——保存一个没改动的表单必须成功。
func TestUpdateIsNotBlockedByTheRowItIsEditing(t *testing.T) {
	service, store := tradeServiceFixture()
	id, err := service.Create(context.Background(), "u1", "p1", aTradeCommand())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := service.Update(context.Background(), "u1", id, aTradeCommand()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(store.created) != 1 {
		t.Fatalf("created = %d", len(store.created))
	}
}

// 把一行改成和另一行一模一样，和记两笔一样会让落袋盈亏翻倍。
func TestUpdateRefusesTurningARowIntoACopyOfAnother(t *testing.T) {
	service, _ := tradeServiceFixture()
	first := aTradeCommand()
	if _, err := service.Create(context.Background(), "u1", "p1", first); err != nil {
		t.Fatalf("Create: %v", err)
	}
	second := aTradeCommand()
	second.Amount += 500
	id, err := service.Create(context.Background(), "u1", "p1", second)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := service.Update(context.Background(), "u1", id, first); !errors.Is(err, ErrDuplicateTrade) {
		t.Fatalf("Update: %v, want ErrDuplicateTrade", err)
	}
}
