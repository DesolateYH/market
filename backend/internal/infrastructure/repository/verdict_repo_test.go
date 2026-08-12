package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newVerdictRepoForTest(t *testing.T) (*VerdictRepository, string) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	ctx := context.Background()
	portfolios := NewPortfolioRepository(conn)
	runs := NewAnalysisRunRepository(conn)
	pid, err := portfolios.Create(ctx, "u1", domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "110022", Amount: 100}},
	})
	if err != nil {
		t.Fatalf("create portfolio: %v", err)
	}
	runID, err := runs.Create(ctx, "u1", pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	return NewVerdictRepository(conn), runID
}

func sampleVerdict(code string, action domain.VerdictAction, confidence int) domain.Verdict {
	return domain.Verdict{
		Code: code, Name: "基金" + code, Action: action, Confidence: confidence,
		HorizonDays: 20, KeyAssumption: "动销回暖", Rationale: "近 3 月跑输同类",
		NavAtVerdict: 2.0, VerdictDate: "2026-08-12",
	}
}

func TestVerdictRepositoryRoundTrips(t *testing.T) {
	repo, runID := newVerdictRepoForTest(t)
	ctx := context.Background()

	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{
		sampleVerdict("110022", domain.VerdictActionTrim, 72),
		sampleVerdict("005827", domain.VerdictActionHold, 55),
	}); err != nil {
		t.Fatalf("ReplaceForRun: %v", err)
	}

	got, err := repo.ListByRun(ctx, "u1", runID)
	if err != nil {
		t.Fatalf("ListByRun: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("期望 2 条，得到 %d", len(got))
	}
	first := got[0]
	if first.Code != "005827" || first.Action != domain.VerdictActionHold {
		t.Fatalf("按代码排序的第一条不对: %+v", first)
	}
	if first.KeyAssumption != "动销回暖" || first.NavAtVerdict != 2.0 || first.VerdictDate != "2026-08-12" {
		t.Fatalf("字段未完整往返: %+v", first)
	}
	if first.ID == "" {
		t.Fatal("写入时应分配 id，结算表要靠它挂载")
	}
}

// A retried analysis produces a second complete set for the same run. Appending
// would let one holding vote twice in the scorecard.
func TestVerdictRepositoryReplacesRatherThanAppends(t *testing.T) {
	repo, runID := newVerdictRepoForTest(t)
	ctx := context.Background()

	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{
		sampleVerdict("110022", domain.VerdictActionAdd, 60),
	}); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{
		sampleVerdict("110022", domain.VerdictActionTrim, 80),
	}); err != nil {
		t.Fatalf("second write: %v", err)
	}

	got, err := repo.ListByRun(ctx, "u1", runID)
	if err != nil {
		t.Fatalf("ListByRun: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("重跑应替换而不是追加，得到 %d 条", len(got))
	}
	if got[0].Action != domain.VerdictActionTrim || got[0].Confidence != 80 {
		t.Fatalf("留下的应是最新一次: %+v", got[0])
	}
}

func TestVerdictRepositoryScopesByAccount(t *testing.T) {
	repo, runID := newVerdictRepoForTest(t)
	ctx := context.Background()
	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{
		sampleVerdict("110022", domain.VerdictActionAdd, 60),
	}); err != nil {
		t.Fatalf("write: %v", err)
	}

	got, err := repo.ListByRun(ctx, "someone-else", runID)
	if err != nil {
		t.Fatalf("ListByRun: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("别的账号不应读到这些判断，得到 %d 条", len(got))
	}
}

func TestVerdictRepositoryListsSinceAndByCode(t *testing.T) {
	repo, runID := newVerdictRepoForTest(t)
	ctx := context.Background()
	old := sampleVerdict("110022", domain.VerdictActionAdd, 60)
	old.CreatedAt = time.Now().Add(-100 * 24 * time.Hour).UTC()
	recent := sampleVerdict("005827", domain.VerdictActionTrim, 70)
	recent.CreatedAt = time.Now().UTC()

	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{old, recent}); err != nil {
		t.Fatalf("write: %v", err)
	}

	within, err := repo.ListSince(ctx, "u1", time.Now().Add(-30*24*time.Hour), 100)
	if err != nil {
		t.Fatalf("ListSince: %v", err)
	}
	if len(within) != 1 || within[0].Code != "005827" {
		t.Fatalf("时间窗口未生效: %+v", within)
	}

	byCode, err := repo.ListByCode(ctx, "u1", " 110022 ", 10)
	if err != nil {
		t.Fatalf("ListByCode: %v", err)
	}
	if len(byCode) != 1 || byCode[0].Code != "110022" {
		t.Fatalf("按代码查询（含空白）未生效: %+v", byCode)
	}
}

func TestVerdictRepositoryUpsertsOutcomesIdempotently(t *testing.T) {
	repo, runID := newVerdictRepoForTest(t)
	ctx := context.Background()
	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{
		sampleVerdict("110022", domain.VerdictActionAdd, 60),
	}); err != nil {
		t.Fatalf("write: %v", err)
	}
	verdicts, _ := repo.ListByRun(ctx, "u1", runID)
	id := verdicts[0].ID

	correct := true
	row := VerdictOutcomeRow{
		VerdictID: id, UserID: "u1", EntryTradeDate: "2026-08-12", EntryNav: 2.0,
		EvalTradeDate: "2026-09-10", EvalNav: 2.1, ReturnPct: 5, Correct: &correct,
		ComputedAt: time.Now().UTC(),
	}
	if err := repo.UpsertOutcome(ctx, row); err != nil {
		t.Fatalf("UpsertOutcome: %v", err)
	}
	row.ReturnPct = 6
	if err := repo.UpsertOutcome(ctx, row); err != nil {
		t.Fatalf("UpsertOutcome 二次: %v", err)
	}

	outcomes, err := repo.ListOutcomes(ctx, "u1", []string{id})
	if err != nil {
		t.Fatalf("ListOutcomes: %v", err)
	}
	// Recomputed on every read: a second row per read would double the sample the
	// accuracy is over.
	if len(outcomes) != 1 {
		t.Fatalf("重算应更新而不是新增，得到 %d 行", len(outcomes))
	}
	if outcomes[id].ReturnPct != 6 || outcomes[id].Correct == nil || !*outcomes[id].Correct {
		t.Fatalf("结算结果不对: %+v", outcomes[id])
	}
}

// An exactly-flat move is stored as NULL, not as false. Persisting it as "wrong"
// would let the storage layer quietly decide a口径 the domain deliberately left
// undecided.
func TestVerdictRepositoryStoresAFlatOutcomeAsUndecided(t *testing.T) {
	repo, runID := newVerdictRepoForTest(t)
	ctx := context.Background()
	if err := repo.ReplaceForRun(ctx, "u1", runID, []domain.Verdict{
		sampleVerdict("110022", domain.VerdictActionAdd, 60),
	}); err != nil {
		t.Fatalf("write: %v", err)
	}
	verdicts, _ := repo.ListByRun(ctx, "u1", runID)
	id := verdicts[0].ID

	if err := repo.UpsertOutcome(ctx, VerdictOutcomeRow{
		VerdictID: id, UserID: "u1", EntryTradeDate: "2026-08-12", EntryNav: 2.0,
		EvalTradeDate: "2026-09-10", EvalNav: 2.0, ReturnPct: 0, Correct: nil,
		ComputedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("UpsertOutcome: %v", err)
	}

	outcomes, err := repo.ListOutcomes(ctx, "u1", []string{id})
	if err != nil {
		t.Fatalf("ListOutcomes: %v", err)
	}
	if outcomes[id].Correct != nil {
		t.Fatalf("零涨跌应存成未判定，得到 %v", *outcomes[id].Correct)
	}
}

func TestVerdictRepositoryListOutcomesWithNoIDsIsNotAQuery(t *testing.T) {
	repo, _ := newVerdictRepoForTest(t)
	got, err := repo.ListOutcomes(context.Background(), "u1", nil)
	if err != nil {
		t.Fatalf("空 id 列表不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("期望空结果，得到 %d", len(got))
	}
}
