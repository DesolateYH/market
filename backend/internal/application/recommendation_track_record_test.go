package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type stubTrackRecord struct {
	record      *domain.RebalanceTrackRecord
	err         error
	calls       int
	hadDeadline bool
}

func (s *stubTrackRecord) TrackRecord(ctx context.Context, _ string) (*domain.RebalanceTrackRecord, error) {
	s.calls++
	_, s.hadDeadline = ctx.Deadline()
	return s.record, s.err
}

func trackRecordRows(n int) []repository.RebalanceTargetRow {
	rows := make([]repository.RebalanceTargetRow, 0, n)
	for i := 0; i < n; i++ {
		row := rebalanceRow("110011", 0.05, 0.20, intPtrApp(85))
		row.RunID = "run-" + string(rune('a'+i))
		rows = append(rows, row)
	}
	return rows
}

func intPtrApp(v int) *int { return &v }

// Long enough to clear the default 20-bar horizon — a short series would make
// every row 还不到评估时点 and the test would pass for the wrong reason.
func risingNavSeries() []domain.FundNetValuePoint {
	values := make([]float64, 0, 25)
	for i := 0; i < 25; i++ {
		values = append(values, 1.0+float64(i)*0.01)
	}
	return verdictNavSeries("2026-07-02", values...)
}

// Below the floor the model gets nothing rather than a record it would act on.
func TestRebalanceTrackRecordIsWithheldUntilThereIsASample(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{"110011": risingNavSeries()}}
	service := NewRebalanceScoreService(RebalanceScoreServiceArgs{
		Targets: &stubRebalanceTargets{rows: trackRecordRows(domain.MinTrackRecordSample - 1)},
		Nav:     nav, Now: fixedNow,
	})
	record, err := service.TrackRecord(context.Background(), "u1")
	if err != nil {
		t.Fatalf("TrackRecord: %v", err)
	}
	if record != nil {
		t.Fatalf("样本不足时不该给记录：%+v", record)
	}
}

func TestRebalanceTrackRecordSummarizesTheSettledAdvice(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{"110011": risingNavSeries()}}
	service := NewRebalanceScoreService(RebalanceScoreServiceArgs{
		Targets: &stubRebalanceTargets{rows: trackRecordRows(domain.MinTrackRecordSample)},
		Nav:     nav, Now: fixedNow,
	})
	record, err := service.TrackRecord(context.Background(), "u1")
	if err != nil {
		t.Fatalf("TrackRecord: %v", err)
	}
	if record == nil {
		t.Fatal("够样本时应给出记录")
	}
	if record.CorrectCount != domain.MinTrackRecordSample {
		t.Fatalf("十条全对：%+v", record)
	}
	if record.WindowDays != DefaultRebalanceWindowDays || record.HorizonDays != DefaultRebalanceHorizonDays {
		t.Fatalf("窗口应与记分卡页一致，好让两处不打架：%+v", record)
	}
}

// The record is one more piece of evidence, not a precondition. A failure to
// settle history must not cost the user this rebalance.
func TestGenerateStillCompletesWhenTheTrackRecordCannotBeRead(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	svc.trackRecord = &stubTrackRecord{err: errors.New("上游挂了")}

	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("结算历史失败不该让本次调仓失败: %v", err)
	}
	// Absent, not empty: the prompt forbids reasoning about a record it was not
	// given, and an empty struct would read as "you have never been right".
	if seen.TrackRecord != nil {
		t.Fatalf("取不到的记录不能当作数据送进提示词: %+v", seen.TrackRecord)
	}
	if repo.store[id].Status != domain.RecommendationRunCompleted {
		t.Fatalf("run 应正常完成：%+v", repo.store[id])
	}
}

func TestGeneratePassesTheTrackRecordToTheAI(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	accuracy := 41.0
	svc.trackRecord = &stubTrackRecord{record: &domain.RebalanceTrackRecord{
		WindowDays: 180, HorizonDays: 20, ScoredCount: 17, CorrectCount: 7, WrongCount: 10,
		AccuracyPct: &accuracy, Note: "准确率分母为 17 个已分出对错的方向性目标",
	}}

	if _, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if seen.TrackRecord == nil || seen.TrackRecord.AccuracyPct == nil || *seen.TrackRecord.AccuracyPct != accuracy {
		t.Fatalf("历史准确率应原样进提示词：%+v", seen.TrackRecord)
	}
}

// Nothing configured is the same state as nothing to say: no record, no crash.
func TestGenerateWorksWithNoTrackRecordSourceAtAll(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	if _, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if seen.TrackRecord != nil {
		t.Fatalf("没有配置来源时不应有记录：%+v", seen.TrackRecord)
	}
}

// The record is a hint and the rebalance is the product. Settling walks one net
// value history per code, so a slow upstream must not be able to hold up the
// thing the user actually asked for.
func TestGenerateBoundsHowLongTheTrackRecordMayTake(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft: domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
	})
	source := &stubTrackRecord{}
	svc.trackRecord = source

	if _, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if source.calls != 1 {
		t.Fatalf("应查一次历史记录，查了 %d 次", source.calls)
	}
	if !source.hadDeadline {
		t.Fatal("结算历史必须带自己的超时，否则一次慢上游会拖住整次调仓")
	}
}
