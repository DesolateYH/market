package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func verdictsSince(action domain.VerdictAction, n int) []domain.Verdict {
	out := make([]domain.Verdict, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, domain.Verdict{
			ID: "v" + string(rune('a'+i)), RunID: "r1", Code: "110022", Action: action,
			Confidence: 85, HorizonDays: 3, VerdictDate: "2026-07-02",
		})
	}
	return out
}

func newVerdictServiceWithHistory(store *stubVerdictStore, nav *stubVerdictNav, generator *stubVerdictGenerator) *VerdictService {
	return NewVerdictService(VerdictServiceArgs{
		Store: store, Generator: generator, Nav: nav, Now: fixedNow,
	})
}

func TestVerdictTrackRecordIsWithheldUntilThereIsASample(t *testing.T) {
	store := &stubVerdictStore{since: verdictsSince(domain.VerdictActionAdd, domain.MinTrackRecordSample-1)}
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110022": verdictNavSeries("2026-07-02", 1.0, 1.01, 1.02, 1.10),
	}}
	service := newVerdictServiceWithHistory(store, nav, &stubVerdictGenerator{})

	record, err := service.TrackRecord(context.Background(), "u1")
	if err != nil {
		t.Fatalf("TrackRecord: %v", err)
	}
	if record != nil {
		t.Fatalf("样本不足时不该给记录：%+v", record)
	}
}

func TestVerdictTrackRecordSummarizesTheSettledJudgements(t *testing.T) {
	store := &stubVerdictStore{since: verdictsSince(domain.VerdictActionAdd, domain.MinTrackRecordSample)}
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110022": verdictNavSeries("2026-07-02", 1.0, 1.01, 1.02, 1.10),
	}}
	service := newVerdictServiceWithHistory(store, nav, &stubVerdictGenerator{})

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
	if record.WindowDays != DefaultScorecardWindowDays {
		t.Fatalf("窗口应与记分卡页一致，好让两处不打架：%+v", record)
	}
}

// The judgements written by this run are not part of the record it was
// calibrated against — settlement happens before they exist.
func TestRecordForRunHandsTheGeneratorTheTrackRecord(t *testing.T) {
	store := &stubVerdictStore{since: verdictsSince(domain.VerdictActionAdd, domain.MinTrackRecordSample)}
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110022": verdictNavSeries("2026-07-02", 1.0, 1.01, 1.02, 1.10),
	}}
	generator := &stubVerdictGenerator{drafts: []domain.VerdictDraft{
		{Code: "110022", Action: domain.VerdictActionAdd, Confidence: 70, KeyAssumption: "动销回暖"},
	}}
	service := newVerdictServiceWithHistory(store, nav, generator)

	service.RecordForRun(context.Background(), "u1", "run-1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if generator.gotRecord == nil {
		t.Fatal("生成结构化判断时应带上历史结算结果")
	}
	if generator.gotRecord.CorrectCount != domain.MinTrackRecordSample {
		t.Fatalf("历史记录未原样传入：%+v", generator.gotRecord)
	}
	if !store.sinceHadDeadline {
		t.Fatal("结算历史必须带自己的超时，否则一次慢上游会拖住整次分析")
	}
}

// The record is a hint. A failure to settle history must not cost the analysis
// its structured judgements — that is the thing the whole feature exists for.
func TestRecordForRunStillWritesJudgementsWhenHistoryCannotBeSettled(t *testing.T) {
	store := &stubVerdictStore{
		since:     verdictsSince(domain.VerdictActionAdd, domain.MinTrackRecordSample),
		sinceErr:  errors.New("库挂了"),
		saveErr:   nil,
		outcomes:  nil,
		savedUser: "",
	}
	generator := &stubVerdictGenerator{drafts: []domain.VerdictDraft{
		{Code: "110022", Action: domain.VerdictActionAdd, Confidence: 70, KeyAssumption: "动销回暖"},
	}}
	service := newVerdictServiceWithHistory(store, &stubVerdictNav{}, generator)

	warnings := service.RecordForRun(context.Background(), "u1", "run-1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if len(store.saved) != 1 {
		t.Fatalf("判断仍应写入，得到 %+v", store.saved)
	}
	// Absent, not empty: the prompt forbids reasoning about a record it was not
	// given, and an empty struct reads as "you have never been right".
	if generator.gotRecord != nil {
		t.Fatalf("取不到的记录不能当作数据送进提示词：%+v", generator.gotRecord)
	}
	for _, warning := range warnings {
		if warning == "" {
			t.Fatal("空警告")
		}
	}
}

func TestVerdictTrackRecordBudgetIsSmallerThanTheAnalysisItself(t *testing.T) {
	if verdictTrackRecordBudget <= 0 || verdictTrackRecordBudget > time.Minute {
		t.Fatalf("结算历史的预算应是分钟以内的一个小数：%v", verdictTrackRecordBudget)
	}
}
