package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type stubVerdictStore struct {
	saved      []domain.Verdict
	savedRunID string
	savedUser  string
	saveErr    error
	byRun      []domain.Verdict
	since      []domain.Verdict
	sinceErr   error
	// sinceHadDeadline records whether the settlement that read this was bounded.
	// The analysis it hangs off has no deadline of its own, so a slow upstream
	// here would hold up the judgements the whole feature exists to write.
	sinceHadDeadline bool
	outcomes         []repository.VerdictOutcomeRow
}

func (s *stubVerdictStore) ReplaceForRun(_ context.Context, userID, runID string, verdicts []domain.Verdict) error {
	s.savedUser, s.savedRunID = userID, runID
	s.saved = verdicts
	return s.saveErr
}
func (s *stubVerdictStore) ListByRun(context.Context, string, string) ([]domain.Verdict, error) {
	return s.byRun, nil
}
func (s *stubVerdictStore) ListSince(ctx context.Context, _ string, _ time.Time, _ int) ([]domain.Verdict, error) {
	_, s.sinceHadDeadline = ctx.Deadline()
	return s.since, s.sinceErr
}
func (s *stubVerdictStore) ListByCode(context.Context, string, string, int) ([]domain.Verdict, error) {
	return s.byRun, nil
}
func (s *stubVerdictStore) UpsertOutcome(_ context.Context, outcome repository.VerdictOutcomeRow) error {
	s.outcomes = append(s.outcomes, outcome)
	return nil
}

type stubVerdictGenerator struct {
	drafts    []domain.VerdictDraft
	err       error
	gotRecord *domain.VerdictTrackRecord
}

func (s *stubVerdictGenerator) Verdicts(_ context.Context, _ domain.PortfolioAnalysis, record *domain.VerdictTrackRecord, _ domain.AIConfig) ([]domain.VerdictDraft, error) {
	s.gotRecord = record
	return s.drafts, s.err
}

type stubVerdictNav struct {
	series map[string][]domain.FundNetValuePoint
	err    map[string]error
	calls  map[string]int
}

func (s *stubVerdictNav) FundNavHistory(_ context.Context, code string) ([]domain.FundNetValuePoint, error) {
	if s.calls == nil {
		s.calls = map[string]int{}
	}
	s.calls[code]++
	if err, ok := s.err[code]; ok {
		return nil, err
	}
	return s.series[code], nil
}

func verdictNavSeries(start string, values ...float64) []domain.FundNetValuePoint {
	day, _ := time.Parse("2006-01-02", start)
	points := make([]domain.FundNetValuePoint, 0, len(values))
	for i, value := range values {
		points = append(points, domain.FundNetValuePoint{
			Date: day.AddDate(0, 0, i).Format("2006-01-02"), NetValue: value,
		})
	}
	return points
}

func fixedNow() time.Time { return time.Date(2026, 8, 12, 3, 0, 0, 0, time.UTC) }

// The report is already written by the time verdicts run. A JSON parse failure
// must degrade to a warning, never take the analysis down with it.
func TestRecordForRunReportsAGenerationFailureAsAWarning(t *testing.T) {
	service := NewVerdictService(VerdictServiceArgs{
		Store:     &stubVerdictStore{},
		Generator: &stubVerdictGenerator{err: errors.New("parse verdict JSON: 无法解析")},
		Now:       fixedNow,
	})

	warnings := service.RecordForRun(context.Background(), "u1", "r1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if len(warnings) != 1 || !strings.Contains(warnings[0], "结构化判断生成失败") {
		t.Fatalf("期望一条降级说明，得到 %v", warnings)
	}
}

func TestRecordForRunStampsTheMarketCalendarDay(t *testing.T) {
	store := &stubVerdictStore{}
	service := NewVerdictService(VerdictServiceArgs{
		Store: store,
		Generator: &stubVerdictGenerator{drafts: []domain.VerdictDraft{
			{Code: "110022", Action: domain.VerdictActionAdd, Confidence: 70, KeyAssumption: "动销回暖"},
		}},
		// 23:30 UTC on the 12th is already the 13th in Shanghai. Stamping the
		// server's day would anchor the evaluation window one bar early.
		Now: func() time.Time { return time.Date(2026, 8, 12, 23, 30, 0, 0, time.UTC) },
	})

	service.RecordForRun(context.Background(), "u1", "r1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if len(store.saved) != 1 {
		t.Fatalf("期望保存 1 条，得到 %d", len(store.saved))
	}
	if store.saved[0].VerdictDate != "2026-08-13" {
		t.Fatalf("判断日应按交易所日历，期望 2026-08-13，得到 %q", store.saved[0].VerdictDate)
	}
}

// The model occasionally emits the same holding twice, once add and once hold.
// Keeping both would let one fund vote twice in the scorecard.
func TestRecordForRunKeepsOnlyTheFirstVerdictPerCode(t *testing.T) {
	store := &stubVerdictStore{}
	service := NewVerdictService(VerdictServiceArgs{
		Store: store,
		Generator: &stubVerdictGenerator{drafts: []domain.VerdictDraft{
			{Code: "110022", Action: domain.VerdictActionAdd, Confidence: 70, KeyAssumption: "a"},
			{Code: "110022", Action: domain.VerdictActionHold, Confidence: 50, KeyAssumption: "b"},
		}},
		Now: fixedNow,
	})

	warnings := service.RecordForRun(context.Background(), "u1", "r1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if len(store.saved) != 1 || store.saved[0].Action != domain.VerdictActionAdd {
		t.Fatalf("重复代码应只留第一条: %+v", store.saved)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "只保留第一条") {
		t.Fatalf("重复应有 warning，得到 %v", warnings)
	}
}

func TestRecordForRunWarnsWhenAVerdictHasNoFalsifiableAssumption(t *testing.T) {
	service := NewVerdictService(VerdictServiceArgs{
		Store: &stubVerdictStore{},
		Generator: &stubVerdictGenerator{drafts: []domain.VerdictDraft{
			{Code: "110022", Action: domain.VerdictActionAdd, Confidence: 70},
		}},
		Now: fixedNow,
	})

	warnings := service.RecordForRun(context.Background(), "u1", "r1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if len(warnings) != 1 || !strings.Contains(warnings[0], "缺少关键假设") {
		t.Fatalf("缺关键假设应有 warning，得到 %v", warnings)
	}
}

func TestRecordForRunRejectsUnusableDraftsButKeepsTheRest(t *testing.T) {
	store := &stubVerdictStore{}
	service := NewVerdictService(VerdictServiceArgs{
		Store: store,
		Generator: &stubVerdictGenerator{drafts: []domain.VerdictDraft{
			{Code: "110022", Action: domain.VerdictActionAdd, Confidence: 70, KeyAssumption: "a"},
			{Code: "005827", Action: "买入", Confidence: 70, KeyAssumption: "b"},
			{Action: domain.VerdictActionAdd, Confidence: 70, KeyAssumption: "c"},
		}},
		Now: fixedNow,
	})

	warnings := service.RecordForRun(context.Background(), "u1", "r1", domain.PortfolioAnalysis{}, domain.AIConfig{})

	if len(store.saved) != 1 || store.saved[0].Code != "110022" {
		t.Fatalf("只应留下合法的一条: %+v", store.saved)
	}
	if len(warnings) != 2 {
		t.Fatalf("两条不合法的都应各自说明，得到 %v", warnings)
	}
}

func TestScorecardSettlesDirectionalVerdictsAgainstTheSeries(t *testing.T) {
	store := &stubVerdictStore{since: []domain.Verdict{
		{ID: "v1", Code: "110022", Action: domain.VerdictActionAdd, Confidence: 85, HorizonDays: 3, VerdictDate: "2026-07-01"},
		{ID: "v2", Code: "005827", Action: domain.VerdictActionTrim, Confidence: 65, HorizonDays: 3, VerdictDate: "2026-07-01"},
	}}
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110022": verdictNavSeries("2026-07-01", 2.00, 2.02, 2.05, 2.10), // +5%，加仓对
		"005827": verdictNavSeries("2026-07-01", 3.00, 2.95, 2.90, 2.85), // -5%，减仓对
	}}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 180)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 2 {
		t.Fatalf("期望 2 条结算，得到 %d（skipped=%+v）", len(result.Outcomes), result.Skipped)
	}
	if result.Scorecard.AccuracyPct == nil || *result.Scorecard.AccuracyPct != 100 {
		t.Fatalf("两条都对，期望 100%%，得到 %v", result.Scorecard.AccuracyPct)
	}
	if len(store.outcomes) != 2 {
		t.Fatalf("结算结果应落库，得到 %d 行", len(store.outcomes))
	}
}

// hold and watch are excluded before any upstream work: they are never scored,
// so a net value fetch for them is a request spent on nothing.
func TestScorecardNeverFetchesHistoryForNonDirectionalVerdicts(t *testing.T) {
	store := &stubVerdictStore{since: []domain.Verdict{
		{ID: "v1", Code: "110022", Action: domain.VerdictActionHold, HorizonDays: 3, VerdictDate: "2026-07-01"},
		{ID: "v2", Code: "005827", Action: domain.VerdictActionWatch, HorizonDays: 3, VerdictDate: "2026-07-01"},
	}}
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{}}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 180)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(nav.calls) != 0 {
		t.Fatalf("维持/观察不应触发净值请求，实际 %v", nav.calls)
	}
	if result.Scorecard.NotDirectionalCount != 2 {
		t.Fatalf("期望 2 条不计方向，得到 %d", result.Scorecard.NotDirectionalCount)
	}
}

// The same fund is judged in every weekly run. One history read per code, not
// per verdict.
func TestScorecardReadsEachCodesHistoryOnce(t *testing.T) {
	store := &stubVerdictStore{since: []domain.Verdict{
		{ID: "v1", Code: "110022", Action: domain.VerdictActionAdd, HorizonDays: 2, VerdictDate: "2026-07-01"},
		{ID: "v2", Code: "110022", Action: domain.VerdictActionAdd, HorizonDays: 2, VerdictDate: "2026-07-02"},
		{ID: "v3", Code: "110022", Action: domain.VerdictActionTrim, HorizonDays: 2, VerdictDate: "2026-07-03"},
	}}
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110022": verdictNavSeries("2026-07-01", 2.00, 2.02, 2.05, 2.10, 2.20, 2.30),
	}}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	if _, err := service.Scorecard(context.Background(), "u1", 180); err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if nav.calls["110022"] != 1 {
		t.Fatalf("同一代码只应取一次净值历史，实际 %d 次", nav.calls["110022"])
	}
}

func TestScorecardSeparatesNotDueFromUnavailable(t *testing.T) {
	store := &stubVerdictStore{since: []domain.Verdict{
		{ID: "v1", Code: "110022", Action: domain.VerdictActionAdd, HorizonDays: 90, VerdictDate: "2026-08-01"},
		{ID: "v2", Code: "005827", Action: domain.VerdictActionAdd, HorizonDays: 3, VerdictDate: "2026-07-01"},
	}}
	nav := &stubVerdictNav{
		series: map[string][]domain.FundNetValuePoint{"110022": verdictNavSeries("2026-08-01", 2.0, 2.1)},
		err:    map[string]error{"005827": errors.New("上游超时")},
	}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 180)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	kinds := map[domain.VerdictSkipKind]int{}
	for _, skip := range result.Skipped {
		kinds[skip.Kind]++
	}
	// "answerable later" shrinks on its own; "never answerable" needs a fix. One
	// number for both hides which is which.
	if kinds[domain.VerdictSkipNotDue] != 1 || kinds[domain.VerdictSkipNavUnavailable] != 1 {
		t.Fatalf("两类跳过应分开计，得到 %v", kinds)
	}
}

func TestScorecardRejectsAnOutOfRangeWindow(t *testing.T) {
	service := NewVerdictService(VerdictServiceArgs{Store: &stubVerdictStore{}, Now: fixedNow})
	if _, err := service.Scorecard(context.Background(), "u1", -1); !errors.Is(err, domain.ErrInvalidBacktest) {
		t.Fatalf("负窗口应报错，得到 %v", err)
	}
	if _, err := service.Scorecard(context.Background(), "u1", maxScorecardWindowDays+1); err == nil {
		t.Fatal("超出上限的窗口应报错")
	}
}

func TestListByRunPutsActionableVerdictsFirst(t *testing.T) {
	store := &stubVerdictStore{byRun: []domain.Verdict{
		{Code: "a", Action: domain.VerdictActionHold, Confidence: 90},
		{Code: "b", Action: domain.VerdictActionExit, Confidence: 60},
	}}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Now: fixedNow})

	got, err := service.ListByRun(context.Background(), "u1", "r1")
	if err != nil {
		t.Fatalf("ListByRun: %v", err)
	}
	if got[0].Code != "b" {
		t.Fatalf("要动手的判断应排前面，得到 %+v", got)
	}
}
