package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeAskUC struct {
	result     application.AskResult
	err        error
	gotUserID  string
	gotCommand application.AskCommand
	calls      int
}

func (f *fakeAskUC) Ask(_ context.Context, userID string, command application.AskCommand) (application.AskResult, error) {
	f.calls++
	f.gotUserID, f.gotCommand = userID, command
	return f.result, f.err
}

func askRouter(t *testing.T, uc *fakeAskUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{AskHandler: NewAskHandler(uc), AllowedOrigins: []string{"*"}})
}

func postAsk(t *testing.T, uc *fakeAskUC, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/ask", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	askRouter(t, uc).ServeHTTP(rec, req)
	return rec
}

func TestAskHandlerAnswersWithTheContextNotes(t *testing.T) {
	uc := &fakeAskUC{result: application.AskResult{
		Answer:       "110022 占 60%。",
		ContextNotes: []string{"穿透覆盖净值的 56.2%"},
	}}

	rec := postAsk(t, uc, `{"question":"哪个占比最大？"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body application.AskResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if body.Answer == "" {
		t.Fatal("答案未返回")
	}
	// The notes say what the answer could and could not draw on; an answer from a
	// portfolio with no quotes must not look like one from a complete picture.
	if len(body.ContextNotes) != 1 {
		t.Fatalf("上下文说明必须回给前端: %+v", body.ContextNotes)
	}
	if uc.gotCommand.PortfolioID != "p1" || uc.gotUserID == "" {
		t.Fatalf("组合 id 或账号未传下去: %+v user=%q", uc.gotCommand, uc.gotUserID)
	}
}

func TestAskHandlerPassesTheHistory(t *testing.T) {
	uc := &fakeAskUC{result: application.AskResult{Answer: "答"}}

	rec := postAsk(t, uc, `{"question":"那第二个呢","history":[{"question":"哪个最危险","answer":"110022"}]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d", rec.Code)
	}
	if len(uc.gotCommand.History) != 1 || uc.gotCommand.History[0].Answer != "110022" {
		t.Fatalf("对话历史未传下去: %+v", uc.gotCommand.History)
	}
}

func TestAskHandlerMapsAnInvalidQuestionTo400(t *testing.T) {
	uc := &fakeAskUC{err: fmt.Errorf("%w：请输入问题", domain.ErrInvalidPortfolio)}

	if rec := postAsk(t, uc, `{"question":"  "}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，得到 %d", rec.Code)
	}
}

// Telling the reader "AI 未配置" is actionable; a 500 sends them looking for a
// server fault that is not there.
func TestAskHandlerMapsAMissingAIConfigTo400(t *testing.T) {
	uc := &fakeAskUC{err: fmt.Errorf("%w：缺少 API Key", domain.ErrInvalidAIConfig)}

	if rec := postAsk(t, uc, `{"question":"问"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，得到 %d", rec.Code)
	}
}

func TestAskHandlerMapsAMissingPortfolioTo404(t *testing.T) {
	uc := &fakeAskUC{err: repository.ErrNotFound}

	if rec := postAsk(t, uc, `{"question":"问"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("期望 404，得到 %d", rec.Code)
	}
}

func TestAskHandlerRejectsAMalformedBody(t *testing.T) {
	uc := &fakeAskUC{}

	if rec := postAsk(t, uc, `{"question":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，得到 %d", rec.Code)
	}
	if uc.calls != 0 {
		t.Fatal("格式错误的请求不应到达用例层")
	}
}

type fakeAssetDetailUC struct {
	detail  application.AssetDetail
	err     error
	gotCode string
}

func (f *fakeAssetDetailUC) Detail(_ context.Context, _, code string) (application.AssetDetail, error) {
	f.gotCode = code
	return f.detail, f.err
}

func TestAssetDetailHandlerReturnsTheDetail(t *testing.T) {
	uc := &fakeAssetDetailUC{detail: application.AssetDetail{
		Code: "110022", Name: "易方达消费",
		HeldIn: []application.AssetHolding{{PortfolioID: "p1", PortfolioName: "核心组合", Amount: 6000, WeightPct: 60}},
	}}
	router := newTestRouter(RouterArgs{
		AssetDetailHandler: NewAssetDetailHandler(uc),
		AllowedOrigins:     []string{"*"},
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets/110022/detail", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	var body application.AssetDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应无法解析: %v", err)
	}
	if body.Name != "易方达消费" || len(body.HeldIn) != 1 {
		t.Fatalf("详情未原样返回: %+v", body)
	}
	if uc.gotCode != "110022" {
		t.Fatalf("代码未传下去，得到 %q", uc.gotCode)
	}
}

// The route sits alongside the static /assets/quote and /assets/quotes; this
// pins that adding the parameterised one did not shadow them.
func TestAssetDetailRouteDoesNotShadowTheQuoteRoutes(t *testing.T) {
	router := newTestRouter(RouterArgs{
		AssetDetailHandler: NewAssetDetailHandler(&fakeAssetDetailUC{}),
		AllowedOrigins:     []string{"*"},
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets/quote?code=110022", nil))

	if rec.Code == http.StatusNotFound {
		t.Fatal("/assets/quote 被参数路由遮蔽了")
	}
}
