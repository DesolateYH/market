package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

// codeVerdict is one judgement on 110022, all of them from the same day so the
// series below settles them identically.
func codeVerdict(id string, action domain.VerdictAction, horizon int) domain.Verdict {
	return domain.Verdict{
		ID: id, Code: "110022", Name: "易方达消费", Action: action,
		Confidence: 70, HorizonDays: horizon, VerdictDate: "2026-07-01",
	}
}

// codeScoreService wires the service with one code's judgements and its history.
// ListByCode on the stub returns byRun, which is what the store fake already does.
func codeScoreService(verdicts []domain.Verdict, nav *stubVerdictNav) *VerdictService {
	return NewVerdictService(VerdictServiceArgs{
		Store: &stubVerdictStore{byRun: verdicts}, Nav: nav, Now: fixedNow,
	})
}

func risingNav() *stubVerdictNav {
	return &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110022": verdictNavSeries("2026-07-01", 2.00, 2.02, 2.05, 2.10), // +5%
	}}
}

// The scorecard answers "is this analysis any good" for the whole account. Standing
// on one holding's page the question is narrower and far more useful — has it been
// right about THIS one — and a global average is designed to erase exactly that.
func TestScoreByCodeCountsHitsAndMissesForOneCode(t *testing.T) {
	// The same +5% move: right after 加仓, wrong after 减仓.
	svc := codeScoreService([]domain.Verdict{
		codeVerdict("v1", domain.VerdictActionAdd, 3),
		codeVerdict("v2", domain.VerdictActionTrim, 3),
	}, risingNav())

	score, err := svc.ScoreByCode(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("ScoreByCode: %v", err)
	}
	if score.Scored != 2 {
		t.Fatalf("scored = %d, want 2 (%+v)", score.Scored, score)
	}
	if score.CorrectCount != 1 || score.WrongCount != 1 {
		t.Fatalf("correct=%d wrong=%d", score.CorrectCount, score.WrongCount)
	}
	// Each judgement carries its own settlement, so the timeline can label its rows
	// instead of only showing a total under them.
	if len(score.Outcomes) != 2 {
		t.Fatalf("outcomes = %d", len(score.Outcomes))
	}
}

// 维持 and 观察 have no direction, so they are not misses. Folding them into the
// denominator would make a cautious analysis look wrong.
func TestScoreByCodeExcludesNonDirectionalCalls(t *testing.T) {
	svc := codeScoreService([]domain.Verdict{
		codeVerdict("v1", domain.VerdictActionAdd, 3),
		codeVerdict("v2", domain.VerdictActionHold, 3),
		codeVerdict("v3", domain.VerdictActionWatch, 3),
	}, risingNav())

	score, _ := svc.ScoreByCode(context.Background(), "u1", "110022")
	if score.Scored != 1 {
		t.Fatalf("scored = %d, want only the directional call", score.Scored)
	}
	if score.NotDirectional != 2 {
		t.Fatalf("not-directional = %d, want 2 counted separately", score.NotDirectional)
	}
	if score.Total != 3 {
		t.Fatalf("total = %d, want every judgement on the code", score.Total)
	}
}

// A judgement whose horizon has not elapsed is not a miss either. Saying so is what
// stops a young analysis reading as a bad one.
func TestScoreByCodeCountsPendingSeparately(t *testing.T) {
	svc := codeScoreService([]domain.Verdict{
		codeVerdict("v1", domain.VerdictActionAdd, 3),
		// 250 trading days out: nowhere near due against a four-point series.
		codeVerdict("v2", domain.VerdictActionAdd, 250),
	}, risingNav())

	score, _ := svc.ScoreByCode(context.Background(), "u1", "110022")
	if score.Scored != 1 || score.PendingCount != 1 {
		t.Fatalf("scored=%d pending=%d", score.Scored, score.PendingCount)
	}
}

// No net value history means nothing can be settled, and that must not read as
// "never judged" or as a run of failures.
func TestScoreByCodeReportsWhatItCouldNotSettle(t *testing.T) {
	nav := &stubVerdictNav{err: map[string]error{"110022": errors.New("upstream down")}}
	svc := codeScoreService([]domain.Verdict{codeVerdict("v1", domain.VerdictActionAdd, 3)}, nav)

	score, err := svc.ScoreByCode(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("a failed upstream must not fail the whole call: %v", err)
	}
	if score.Scored != 0 || score.UnscorableCount != 1 {
		t.Fatalf("scored=%d unscorable=%d", score.Scored, score.UnscorableCount)
	}
	if score.CorrectCount != 0 || score.WrongCount != 0 {
		t.Fatalf("an unsettled judgement was counted as an outcome: %+v", score)
	}
}

// A code nobody has judged has nothing to say, which is a different thing from a
// code judged and got wrong.
func TestScoreByCodeWithNoJudgements(t *testing.T) {
	svc := codeScoreService(nil, risingNav())

	score, err := svc.ScoreByCode(context.Background(), "u1", "110022")
	if err != nil {
		t.Fatalf("ScoreByCode: %v", err)
	}
	if score.Total != 0 || score.Scored != 0 || len(score.Outcomes) != 0 {
		t.Fatalf("score = %+v", score)
	}
}

// One history read for the code however many times it has been judged: the same
// holding is judged in every weekly run.
func TestScoreByCodeReadsTheHistoryOnce(t *testing.T) {
	nav := risingNav()
	svc := codeScoreService([]domain.Verdict{
		codeVerdict("v1", domain.VerdictActionAdd, 3),
		codeVerdict("v2", domain.VerdictActionAdd, 3),
		codeVerdict("v3", domain.VerdictActionTrim, 3),
	}, nav)

	if _, err := svc.ScoreByCode(context.Background(), "u1", "110022"); err != nil {
		t.Fatalf("ScoreByCode: %v", err)
	}
	if nav.calls["110022"] != 1 {
		t.Fatalf("read the net value history %d times for one code", nav.calls["110022"])
	}
}

// Average return over one code's calls is a two-or-three-sample number as often as
// not, so it is nil below a floor rather than printed as if it meant something.
func TestScoreByCodeWithholdsAnAverageBelowTheSampleFloor(t *testing.T) {
	svc := codeScoreService([]domain.Verdict{codeVerdict("v1", domain.VerdictActionAdd, 3)}, risingNav())

	score, _ := svc.ScoreByCode(context.Background(), "u1", "110022")
	if score.Scored != 1 {
		t.Fatalf("scored = %d", score.Scored)
	}
	if score.AvgReturnPct != nil {
		t.Fatalf("an average over one settled call was published: %v", *score.AvgReturnPct)
	}
}
