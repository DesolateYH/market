package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeVerdictUC struct {
	verdicts   []domain.Verdict
	scorecard  application.VerdictScorecardResult
	scoreErr   error
	gotUserID  string
	gotRunID   string
	gotCode    string
	gotLimit   int
	gotWindow  int
	scoreCalls int
}

func (f *fakeVerdictUC) ListByRun(_ context.Context, userID, runID string) ([]domain.Verdict, error) {
	f.gotUserID, f.gotRunID = userID, runID
	return f.verdicts, nil
}

func (f *fakeVerdictUC) ListByCode(_ context.Context, userID, code string, limit int) ([]domain.Verdict, error) {
	f.gotUserID, f.gotCode, f.gotLimit = userID, code, limit
	return f.verdicts, nil
}

func (f *fakeVerdictUC) Scorecard(_ context.Context, userID string, windowDays int) (application.VerdictScorecardResult, error) {
	f.scoreCalls++
	f.gotUserID, f.gotWindow = userID, windowDays
	return f.scorecard, f.scoreErr
}

func verdictRouter(t *testing.T, uc *fakeVerdictUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		VerdictHandler: NewVerdictHandler(uc),
		AllowedOrigins: []string{"*"},
	})
}

func TestVerdictHandlerListsARunsVerdicts(t *testing.T) {
	uc := &fakeVerdictUC{verdicts: []domain.Verdict{
		{ID: "v1", Code: "110022", Action: domain.VerdictActionTrim, Confidence: 72, KeyAssumption: "动销回暖"},
	}}

	rec := httptest.NewRecorder()
	verdictRouter(t, uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analysis-runs/r1/verdicts", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Verdicts []domain.Verdict `json:"verdicts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if len(body.Verdicts) != 1 || body.Verdicts[0].KeyAssumption != "动销回暖" {
		t.Fatalf("判断未原样返回: %+v", body.Verdicts)
	}
	if uc.gotRunID != "r1" || uc.gotUserID == "" {
		t.Fatalf("路由参数或账号作用域未传下去: run=%q user=%q", uc.gotRunID, uc.gotUserID)
	}
}

func TestVerdictHandlerReturnsTheScorecard(t *testing.T) {
	accuracy := 62.5
	uc := &fakeVerdictUC{scorecard: application.VerdictScorecardResult{
		WindowDays: 180,
		Scorecard: domain.VerdictScorecard{
			VerdictsTotal: 20, ScoredCount: 8, CorrectCount: 5, WrongCount: 3,
			AccuracyPct: &accuracy, DenominatorNote: "准确率分母为 8 条…",
			Caveats: []string{"维持与观察不计方向"},
		},
	}}

	rec := httptest.NewRecorder()
	verdictRouter(t, uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/verdict-scorecard?days=180", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body application.VerdictScorecardResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if body.Scorecard.AccuracyPct == nil || *body.Scorecard.AccuracyPct != 62.5 {
		t.Fatalf("准确率未返回: %+v", body.Scorecard)
	}
	if body.Scorecard.DenominatorNote == "" || len(body.Scorecard.Caveats) == 0 {
		t.Fatal("分母说明与口径说明必须跟着数字一起回给前端")
	}
	if uc.gotWindow != 180 {
		t.Fatalf("窗口未传下去，得到 %d", uc.gotWindow)
	}
}

// The window is part of what the answer means. Quietly falling back to the
// default answers a different question than the one asked.
func TestVerdictHandlerRejectsAMalformedWindowInsteadOfDefaulting(t *testing.T) {
	for _, raw := range []string{"0", "-5", "abc", "3.5"} {
		uc := &fakeVerdictUC{}
		rec := httptest.NewRecorder()
		verdictRouter(t, uc).ServeHTTP(rec,
			httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/verdict-scorecard?days=%s", raw), nil))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("days=%s 期望 400，得到 %d", raw, rec.Code)
		}
		if uc.scoreCalls != 0 {
			t.Fatalf("days=%s 不应到达用例层", raw)
		}
	}
}

func TestVerdictHandlerAllowsAnAbsentWindow(t *testing.T) {
	uc := &fakeVerdictUC{}
	rec := httptest.NewRecorder()
	verdictRouter(t, uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/verdict-scorecard", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("不带 days 应走默认窗口，得到 %d", rec.Code)
	}
	if uc.gotWindow != 0 {
		t.Fatalf("不带 days 时应把 0 交给用例层去取默认，得到 %d", uc.gotWindow)
	}
}

func TestVerdictHandlerRequiresACodeForTheTimeline(t *testing.T) {
	rec := httptest.NewRecorder()
	verdictRouter(t, &fakeVerdictUC{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/verdicts", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺代码应 400，得到 %d", rec.Code)
	}
}

func TestVerdictHandlerPassesTheCodeAndLimit(t *testing.T) {
	uc := &fakeVerdictUC{}
	rec := httptest.NewRecorder()
	verdictRouter(t, uc).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/verdicts?code=110022&limit=5", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d", rec.Code)
	}
	if uc.gotCode != "110022" || uc.gotLimit != 5 {
		t.Fatalf("参数未传下去: code=%q limit=%d", uc.gotCode, uc.gotLimit)
	}
}

func TestVerdictHandlerRejectsAMalformedLimit(t *testing.T) {
	rec := httptest.NewRecorder()
	verdictRouter(t, &fakeVerdictUC{}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/verdicts?code=110022&limit=-1", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 limit 应 400，得到 %d", rec.Code)
	}
}

func TestVerdictHandlerMapsAnInvalidWindowErrorTo400(t *testing.T) {
	uc := &fakeVerdictUC{scoreErr: fmt.Errorf("%w：统计窗口需在 1-730 天之间", domain.ErrInvalidBacktest)}

	rec := httptest.NewRecorder()
	verdictRouter(t, uc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/verdict-scorecard?days=9999", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("用例层的参数错误应映射为 400，得到 %d", rec.Code)
	}
}
