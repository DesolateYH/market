package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func completeRunWithTargets(t *testing.T, repo *RecommendationRepository, userID, portfolioID string, run domain.RecommendationRun) string {
	t.Helper()
	runID, err := repo.Create(context.Background(), userID, portfolioID, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	run.PortfolioID = portfolioID
	run.TriggeredBy = domain.TriggeredByManual
	run.RiskProfile = domain.RiskProfileBalanced
	if err := repo.Complete(context.Background(), runID, run); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	return runID
}

// The weight the book held when the advice was written lives on the action row,
// not on the target — and it is the only thing that says which way the target
// was betting.
func TestListTargetsSinceCarriesTheWeightTheBookHeld(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	const userID = "u1"
	portfolioID, err := portfolioRepo.Create(ctx, userID, domain.Portfolio{
		Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	confidence := 85
	runID := completeRunWithTargets(t, repo, userID, portfolioID, domain.RecommendationRun{
		CashAmount: 200, TotalAssetAmount: 1200,
		Targets: []domain.RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.5, Validated: true, Confidence: &confidence},
			{Code: "110022", Name: "Fund B", TargetWeight: 0.2, Validated: false},
		},
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "110011", Name: "Fund A", Amount: 400, CurrentWeight: 0.1, TargetWeight: 0.5, Executable: true},
			{Type: domain.RecommendationActionWatch, Code: "110022", Name: "Fund B", TargetWeight: 0.2},
		},
	})

	rows, err := repo.ListTargetsSince(ctx, userID, time.Unix(0, 0), 100)
	if err != nil {
		t.Fatalf("ListTargetsSince: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应返回两个目标，得到 %d", len(rows))
	}
	byCode := map[string]RebalanceTargetRow{}
	for _, row := range rows {
		byCode[row.Code] = row
	}
	first := byCode["110011"]
	if first.RunID != runID || first.PortfolioID != portfolioID {
		t.Fatalf("目标应带上它所属的 run 与组合：%+v", first)
	}
	if first.CurrentWeight == nil || *first.CurrentWeight != 0.1 {
		t.Fatalf("当时持仓权重应取自调仓单，得到 %v", first.CurrentWeight)
	}
	if first.TargetWeight != 0.5 || !first.Validated {
		t.Fatalf("目标权重/校验状态错了：%+v", first)
	}
	if first.Confidence == nil || *first.Confidence != 85 {
		t.Fatalf("置信度应原样带出，得到 %v", first.Confidence)
	}
	if first.RunAt.IsZero() {
		t.Fatal("run 的时间戳是定位入场 bar 的唯一依据，不能为零值")
	}
	// A target that failed validation never became a trade; it still comes back so
	// the scorecard can say why it is not counted rather than shrinking silently.
	if second := byCode["110022"]; second.Validated {
		t.Fatalf("未通过校验的目标应如实标记：%+v", second)
	}
	// No confidence recorded stays absent — a pointer to zero would be a claim.
	if byCode["110022"].Confidence != nil {
		t.Fatalf("没给置信度的目标不应变成 0，得到 %v", *byCode["110022"].Confidence)
	}
}

// A run still going, or one that failed, produced no advice anybody could act
// on. Counting its targets would put rows in the denominator that were never
// shown to anyone.
func TestListTargetsSinceSkipsRunsThatNeverFinished(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	const userID = "u1"
	portfolioID, err := portfolioRepo.Create(ctx, userID, domain.Portfolio{Name: "Core", CashAmount: 100, RiskProfile: domain.RiskProfileBalanced})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	if _, err := repo.Create(ctx, userID, portfolioID, domain.TriggeredByManual); err != nil {
		t.Fatalf("Create running run: %v", err)
	}
	failedID, err := repo.Create(ctx, userID, portfolioID, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Fail(ctx, failedID, "上游挂了"); err != nil {
		t.Fatalf("Fail: %v", err)
	}
	completeRunWithTargets(t, repo, userID, portfolioID, domain.RecommendationRun{
		TotalAssetAmount: 100,
		Targets:          []domain.RecommendationTarget{{Code: "110011", TargetWeight: 0.3, Validated: true}},
		Actions:          []domain.RecommendationAction{{Type: domain.RecommendationActionBuy, Code: "110011", Amount: 30, CurrentWeight: 0, TargetWeight: 0.3, Executable: true}},
	})

	rows, err := repo.ListTargetsSince(ctx, userID, time.Unix(0, 0), 100)
	if err != nil {
		t.Fatalf("ListTargetsSince: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("只有已完成的 run 该被结算，得到 %d 条", len(rows))
	}
}

func TestListTargetsSinceIsScopedToOneAccountAndWindow(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	mine, err := portfolioRepo.Create(ctx, "u1", domain.Portfolio{Name: "Mine", CashAmount: 100, RiskProfile: domain.RiskProfileBalanced})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	theirs, err := portfolioRepo.Create(ctx, "u2", domain.Portfolio{Name: "Theirs", CashAmount: 100, RiskProfile: domain.RiskProfileBalanced})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	target := []domain.RecommendationTarget{{Code: "110011", TargetWeight: 0.3, Validated: true}}
	action := []domain.RecommendationAction{{Type: domain.RecommendationActionBuy, Code: "110011", Amount: 30, TargetWeight: 0.3, Executable: true}}
	completeRunWithTargets(t, repo, "u1", mine, domain.RecommendationRun{TotalAssetAmount: 100, Targets: target, Actions: action})
	completeRunWithTargets(t, repo, "u2", theirs, domain.RecommendationRun{TotalAssetAmount: 100, Targets: target, Actions: action})

	rows, err := repo.ListTargetsSince(ctx, "u1", time.Unix(0, 0), 100)
	if err != nil {
		t.Fatalf("ListTargetsSince: %v", err)
	}
	if len(rows) != 1 || rows[0].PortfolioID != mine {
		t.Fatalf("只应看到自己账号的目标：%+v", rows)
	}
	// The window cuts on the run's own timestamp; a future cut-off yields nothing.
	future, err := repo.ListTargetsSince(ctx, "u1", time.Now().Add(24*time.Hour), 100)
	if err != nil {
		t.Fatalf("ListTargetsSince: %v", err)
	}
	if len(future) != 0 {
		t.Fatalf("窗口之外不应返回目标，得到 %d 条", len(future))
	}
}
