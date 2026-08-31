package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeRebalanceScoreUC struct {
	result    application.RebalanceScorecardResult
	err       error
	gotUserID string
	gotArgs   application.RebalanceScorecardArgs
	calls     int
}

func (f *fakeRebalanceScoreUC) Scorecard(_ context.Context, userID string, args application.RebalanceScorecardArgs) (application.RebalanceScorecardResult, error) {
	f.calls++
	f.gotUserID, f.gotArgs = userID, args
	return f.result, f.err
}

func rebalanceScoreRouter(t *testing.T, uc *fakeRebalanceScoreUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		RebalanceScoreHandler: NewRebalanceScoreHandler(uc),
		AllowedOrigins:        []string{"*"},
	})
}

func TestRebalanceScoreHandlerReturnsTheScorecard(t *testing.T) {
	accuracy := 62.5
	uc := &fakeRebalanceScoreUC{result: application.RebalanceScorecardResult{
		WindowDays: 180, HorizonDays: 20,
		Scorecard: domain.RebalanceScorecard{
			TargetsTotal: 3, ScoredCount: 2, CorrectCount: 1, WrongCount: 1, AccuracyPct: &accuracy,
		},
		Outcomes: []domain.RebalanceTargetOutcome{
			{Code: "110022", Direction: domain.RebalanceDirectionIncrease, ReturnPct: 4.2},
		},
		Skipped: []domain.RebalanceTargetSkip{
			{Code: "005827", Kind: domain.RebalanceSkipNotDue, Reason: "还不到评估时点"},
		},
	}}

	rec := httptest.NewRecorder()
	rebalanceScoreRouter(t, uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/rebalance-scorecard", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body application.RebalanceScorecardResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if body.Scorecard.AccuracyPct == nil || *body.Scorecard.AccuracyPct != accuracy {
		t.Fatalf("准确率未原样返回: %+v", body.Scorecard)
	}
	// The skipped rows are the denominator's explanation; dropping them from the
	// wire would leave the page unable to say why the count is what it is.
	if len(body.Skipped) != 1 || body.Skipped[0].Reason == "" {
		t.Fatalf("跳过项及其原因必须一并返回: %+v", body.Skipped)
	}
	if uc.gotArgs.WindowDays != 0 || uc.gotArgs.HorizonDays != 0 {
		t.Fatalf("没带参数时应交给 service 决定默认值，得到 %+v", uc.gotArgs)
	}
}

func TestRebalanceScoreHandlerPassesTheWindowAndHorizonThrough(t *testing.T) {
	uc := &fakeRebalanceScoreUC{}
	rec := httptest.NewRecorder()
	rebalanceScoreRouter(t, uc).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/rebalance-scorecard?days=90&horizon=60", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	if uc.gotArgs.WindowDays != 90 || uc.gotArgs.HorizonDays != 60 {
		t.Fatalf("窗口与评估周期未透传: %+v", uc.gotArgs)
	}
}

// Quietly answering a different question is worse than refusing this one: both
// numbers are part of what the answer means.
func TestRebalanceScoreHandlerRejectsNonsenseParameters(t *testing.T) {
	for _, query := range []string{"?days=0", "?days=-1", "?days=abc", "?horizon=0", "?horizon=-3", "?horizon=x"} {
		uc := &fakeRebalanceScoreUC{}
		rec := httptest.NewRecorder()
		rebalanceScoreRouter(t, uc).ServeHTTP(rec,
			httptest.NewRequest(http.MethodGet, "/api/rebalance-scorecard"+query, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s 期望 400，得到 %d: %s", query, rec.Code, rec.Body.String())
		}
		if uc.calls != 0 {
			t.Fatalf("%s 不应打到 service", query)
		}
	}
}

func TestRebalanceScoreHandlerTurnsAnOutOfRangeWindowInto400(t *testing.T) {
	uc := &fakeRebalanceScoreUC{err: fmt.Errorf("%w：统计窗口需在 1-730 天之间", domain.ErrInvalidBacktest)}
	rec := httptest.NewRecorder()
	rebalanceScoreRouter(t, uc).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/rebalance-scorecard?days=5000", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，得到 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRebalanceScoreHandlerReports500ForEverythingElse(t *testing.T) {
	uc := &fakeRebalanceScoreUC{err: errors.New("库挂了")}
	rec := httptest.NewRecorder()
	rebalanceScoreRouter(t, uc).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/rebalance-scorecard", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("期望 500，得到 %d: %s", rec.Code, rec.Body.String())
	}
}
