package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newIndustryTestDB(t *testing.T) *IndustryRunRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.ExecContext(context.Background(),
		`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES (?, ?, 'h', 'user', 0, 0)`,
		"u1", "u1"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return NewIndustryRunRepository(conn)
}

func TestIndustryRunCompleteAndGet(t *testing.T) {
	repo := newIndustryTestDB(t)
	ctx := context.Background()
	ind := domain.Industry{Key: "baijiu", Label: "食品饮料/白酒"}
	id, err := repo.Create(ctx, "u1", ind)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	drawdown := -12.5
	run := domain.IndustryFundRun{
		Report:   "报告",
		Warnings: []string{"仅供研究"},
		Picks: []domain.IndustryFundPick{
			{Code: "161725", Name: "白酒A", Return1Y: 12.3, Score: 0.91, Reason: "龙头", RiskNote: "波动",
				PositionNote: "距近期高点回撤 12.5%，未追高", DrawdownFromRecentHighPct: &drawdown, Position: 0},
		},
	}
	if err := repo.Complete(ctx, id, run); err != nil {
		t.Fatalf("complete: %v", err)
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != domain.IndustryRunCompleted || got.IndustryKey != "baijiu" || got.Report != "报告" {
		t.Fatalf("unexpected run: %+v", got)
	}
	if len(got.Picks) != 1 || got.Picks[0].Code != "161725" || got.Picks[0].Score != 0.91 {
		t.Fatalf("unexpected picks: %+v", got.Picks)
	}
	if got.Picks[0].PositionNote != "距近期高点回撤 12.5%，未追高" {
		t.Fatalf("position note lost in round-trip: %+v", got.Picks[0])
	}
	if got.Picks[0].DrawdownFromRecentHighPct == nil || *got.Picks[0].DrawdownFromRecentHighPct != -12.5 {
		t.Fatalf("drawdown lost in round-trip: %+v", got.Picks[0].DrawdownFromRecentHighPct)
	}
	if len(got.Warnings) != 1 {
		t.Fatalf("unexpected warnings: %+v", got.Warnings)
	}
}

func TestIndustryRunFailAndUserIsolationAndList(t *testing.T) {
	repo := newIndustryTestDB(t)
	ctx := context.Background()
	id, _ := repo.Create(ctx, "u1", domain.Industry{Key: "keji", Label: "科技/TMT"})
	if err := repo.Fail(ctx, id, "该行业暂未找到候选基金"); err != nil {
		t.Fatalf("fail: %v", err)
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != domain.IndustryRunFailed || got.ErrorMessage == "" {
		t.Fatalf("expected failed with message, got %+v", got)
	}
	if _, err := repo.Get(ctx, "other-user", id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for other user, got %v", err)
	}
	summaries, err := repo.ListRecent(ctx, "u1", 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(summaries) != 1 || summaries[0].IndustryKey != "keji" {
		t.Fatalf("unexpected summaries: %+v", summaries)
	}
}

// The entry net value is what a later backtest divides by, so it has to survive
// the pick round-trip — and a fund whose net value could not be read has to come
// back nil, not 0. Picks are DELETE-then-INSERTed on every Complete, so this is
// also the only place the value is durable.
func TestIndustryRunPicksRoundTripTheEntryNetValueIncludingUnknown(t *testing.T) {
	repo := newIndustryTestDB(t)
	ctx := context.Background()
	id, _ := repo.Create(ctx, "u1", domain.Industry{Key: "baijiu", Label: "食品饮料/白酒"})
	nav := 2.2952
	run := domain.IndustryFundRun{Picks: []domain.IndustryFundPick{
		{Code: "161725", Name: "白酒A", EntryNav: &nav, EntryNavDate: "2026-08-03", Position: 0},
		{Code: "110011", Name: "基金B", Position: 1},
	}}
	if err := repo.Complete(ctx, id, run); err != nil {
		t.Fatalf("complete: %v", err)
	}

	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.Picks) != 2 {
		t.Fatalf("expected 2 picks, got %d", len(got.Picks))
	}
	if got.Picks[0].EntryNav == nil || *got.Picks[0].EntryNav != 2.2952 || got.Picks[0].EntryNavDate != "2026-08-03" {
		t.Fatalf("entry net value lost: %+v @ %q", got.Picks[0].EntryNav, got.Picks[0].EntryNavDate)
	}
	if got.Picks[1].EntryNav != nil {
		t.Fatalf("unknown entry net value came back as %v — 0 would read as a real price", *got.Picks[1].EntryNav)
	}
	if got.Picks[1].EntryNavDate != "" {
		t.Fatalf("entry date = %q, want empty", got.Picks[1].EntryNavDate)
	}

	// SQLite is loose about types; check the column really holds NULL so a later
	// aggregate query cannot average a 0 in.
	var nulls int
	if err := repo.db.GetContext(ctx, &nulls,
		`SELECT COUNT(*) FROM industry_recommendation_pick
		 WHERE industry_recommendation_run_id = ? AND entry_nav IS NULL`, id); err != nil {
		t.Fatalf("count nulls: %v", err)
	}
	if nulls != 1 {
		t.Fatalf("rows with NULL entry_nav = %d, want 1", nulls)
	}
}
