package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeAssistantUC struct {
	turnResult   application.AssistantTurnResult
	turnErr      error
	applyResult  application.AssistantApplyResult
	applyErr     error
	gotTurn      application.AssistantTurnCommand
	gotImageTurn application.AssistantTurnImageCommand
	gotProposal  domain.Proposal
	turns        int
}

func (f *fakeAssistantUC) Turn(_ context.Context, _ string, cmd application.AssistantTurnCommand) (application.AssistantTurnResult, error) {
	f.turns++
	f.gotTurn = cmd
	return f.turnResult, f.turnErr
}

func (f *fakeAssistantUC) Apply(_ context.Context, _ string, p domain.Proposal) (application.AssistantApplyResult, error) {
	f.gotProposal = p
	return f.applyResult, f.applyErr
}

func assistantRouter(uc *fakeAssistantUC) http.Handler {
	return newTestRouter(RouterArgs{
		AssistantHandler: NewAssistantHandler(uc),
		AllowedOrigins:   []string{"*"},
	})
}

// postAssistant sends a raw JSON body. Separate from the package's postJSON, which
// marshals a value and would turn a JSON string into a quoted string.
func postAssistant(t *testing.T, r http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestAssistantTurnReturnsTheProposals(t *testing.T) {
	uc := &fakeAssistantUC{turnResult: application.AssistantTurnResult{
		Proposals: []domain.Proposal{{
			Kind: domain.ProposalAddTrade, Summary: "我理解成：记一笔流水", PortfolioID: "p1",
			Trade: &domain.TradeProposal{Code: "110022", Side: domain.TradeSideBuy, Amount: 1000},
		}},
	}}
	rec := postAssistant(t, assistantRouter(uc), "/api/assistant/turn",
		`{"message":"昨天买了 1000 块 110022","portfolio_id":"p1"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out application.AssistantTurnResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Proposals) != 1 || out.Proposals[0].Trade == nil {
		t.Fatalf("proposals = %+v", out.Proposals)
	}
	// 当前账本要传下去——它是「加进哪本账」最好的线索。
	if uc.gotTurn.CurrentPortfolioID != "p1" {
		t.Fatalf("portfolio id = %q", uc.gotTurn.CurrentPortfolioID)
	}
}

// 输入不合法是 400，provider 挂了是 5xx —— 两者不能混。
func TestAssistantTurnMapsAValidationErrorTo400(t *testing.T) {
	uc := &fakeAssistantUC{turnErr: domain.ErrInvalidPortfolio}
	rec := postAssistant(t, assistantRouter(uc), "/api/assistant/turn", `{"message":"  "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestAssistantTurnMapsAProviderFailureToAServerError(t *testing.T) {
	uc := &fakeAssistantUC{turnErr: errors.New("upstream down")}
	rec := postAssistant(t, assistantRouter(uc), "/api/assistant/turn", `{"message":"x"}`)
	if rec.Code < 500 {
		t.Fatalf("status=%d, want a 5xx for a provider failure", rec.Code)
	}
}

func TestAssistantApplyReportsWhatItDid(t *testing.T) {
	uc := &fakeAssistantUC{applyResult: application.AssistantApplyResult{Applied: "已记一笔流水"}}
	rec := postAssistant(t, assistantRouter(uc), "/api/assistant/apply",
		`{"proposal":{"kind":"add_trade","portfolio_id":"p1","trade":{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}}}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.gotProposal.Kind != domain.ProposalAddTrade || uc.gotProposal.Trade == nil {
		t.Fatalf("proposal = %+v", uc.gotProposal)
	}
	if uc.gotProposal.Trade.Amount != 1000 {
		t.Fatalf("amount = %.2f", uc.gotProposal.Trade.Amount)
	}
}

// 校验没过是一次正常的回答：什么都没写，但这不是错误。
func TestAssistantApplyReturns200WithProblems(t *testing.T) {
	uc := &fakeAssistantUC{applyResult: application.AssistantApplyResult{
		Problems: []string{"流水无效：请填写金额"},
	}}
	rec := postAssistant(t, assistantRouter(uc), "/api/assistant/apply",
		`{"proposal":{"kind":"add_trade","portfolio_id":"p1","trade":{"code":"110022","side":"buy","amount":0}}}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var out application.AssistantApplyResult
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Problems) != 1 {
		t.Fatalf("problems = %+v", out.Problems)
	}
}

func TestAssistantApplyRejectsAMalformedBody(t *testing.T) {
	rec := postAssistant(t, assistantRouter(&fakeAssistantUC{}), "/api/assistant/apply", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

// 每轮至少两次模型调用，而抽屉是全局的、随手一个回车就是一次调用。全局 60/分钟
// 对这个太宽。
func TestAssistantTurnIsRateLimitedHarderThanTheGlobalLimit(t *testing.T) {
	uc := &fakeAssistantUC{}
	r := assistantRouter(uc)
	limited := false
	for i := 0; i < assistantTurnsPerMinute+2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/assistant/turn",
			strings.NewReader(`{"message":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.20:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("%d turns went through unthrottled", assistantTurnsPerMinute+2)
	}
	if assistantTurnsPerMinute > 30 {
		t.Fatalf("%d a minute is not a meaningful bound on model calls", assistantTurnsPerMinute)
	}
}

// 确认一笔提案不该被聊天的额度限制住——用户可能一次确认好几张卡。
func TestAssistantApplyIsNotBoundByTheTurnLimit(t *testing.T) {
	uc := &fakeAssistantUC{applyResult: application.AssistantApplyResult{Applied: "ok"}}
	r := assistantRouter(uc)
	body := `{"proposal":{"kind":"watchlist_add","watchlist":{"name":"候选池","items":[{"code":"600519"}]}}}`
	for i := 0; i < assistantTurnsPerMinute+2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/assistant/apply", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.21:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("apply %d was throttled by the turn limit", i+1)
		}
	}
}
