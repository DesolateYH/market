package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeRouterGenerator struct {
	reply     string
	err       error
	gotSystem string
	gotUser   string
	calls     int
}

func (f *fakeRouterGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	f.calls++
	f.gotSystem, f.gotUser = systemPrompt, userPrompt
	return f.reply, f.err
}

func routeRequest() application.AssistantRouteRequest {
	return application.AssistantRouteRequest{
		Message:            "昨天买了 1000 块 110022",
		CurrentPortfolioID: "p1",
		Index: application.AssistantIndex{Books: []application.AssistantBook{
			{ID: "p1", Name: "主组合", Codes: []string{"110022"}},
			{ID: "p2", Name: "卫星组合"},
		}},
	}
}

func TestRouteParsesTheIntentAndTheBook(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"add_trade","portfolio_id":"p2"}`}
	got, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if got.Intent != application.IntentAddTrade || got.PortfolioID != "p2" {
		t.Fatalf("route = %+v", got)
	}
}

// 模型编了一个不存在的账本 id 就等于在指一本别人的账。清掉，让前端出选择器。
func TestRouteClearsABookIDTheIndexDoesNotContain(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"add_trade","portfolio_id":"p-made-up"}`}
	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if got.PortfolioID != "" {
		t.Fatalf("portfolio id = %q, want it cleared", got.PortfolioID)
	}
}

// 没见过的意图一律降级成 unknown，绝不放一个编出来的意图往下走。
func TestRouteMapsAnUnknownIntentToUnknown(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"delete_everything"}`}
	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if got.Intent != application.IntentUnknown {
		t.Fatalf("intent = %q", got.Intent)
	}
}

// 「没读懂」和「AI 没连上」必须是两个可区分的失败，否则 provider 宕机看起来像用户
// 表达不清。这里只保证解析失败会报错；分辨两者是 Task 5 的事。
func TestRouteFailsOnUnparseableOutput(t *testing.T) {
	gen := &fakeRouterGenerator{reply: "我觉得你想记一笔流水"}
	if _, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("expected an error for output that is not JSON")
	}
}

func TestRoutePropagatesAGeneratorFailure(t *testing.T) {
	gen := &fakeRouterGenerator{err: errors.New("upstream down")}
	if _, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("expected the generator error to propagate")
	}
}

// 带图而文字没给线索时默认按持仓截图走——远比交易记录常见，而且猜错只损失一次识别。
func TestRouteDefaultsAnImageToImportWhenTheTextSaysNothing(t *testing.T) {
	req := routeRequest()
	req.Message = ""
	req.HasImage = true
	gen := &fakeRouterGenerator{reply: `{"intent":"unknown"}`}

	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), req, domain.AIConfig{})
	if got.Intent != application.IntentImportHoldings {
		t.Fatalf("intent = %q, want import_holdings", got.Intent)
	}
}

// 没带图时 unknown 就是 unknown，不许升级成导入。
func TestRouteKeepsUnknownWithoutAnImage(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"unknown","reply":"没读懂"}`}
	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if got.Intent != application.IntentUnknown || got.Reply != "没读懂" {
		t.Fatalf("route = %+v", got)
	}
}

// 路由必须看得到索引（否则解析不出「主组合」）和消息本身，且必须被告知有没有图。
func TestRoutePromptCarriesTheIndexTheMessageAndTheImageFlag(t *testing.T) {
	req := routeRequest()
	req.HasImage = true
	gen := &fakeRouterGenerator{reply: `{"intent":"import_holdings"}`}

	if _, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), req, domain.AIConfig{}); err != nil {
		t.Fatalf("Route: %v", err)
	}
	for _, want := range []string{"主组合", "p1", "昨天买了 1000 块 110022", "有一张图片"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
	if !strings.Contains(gen.gotSystem, "只输出 JSON") {
		t.Fatalf("system prompt = %q", gen.gotSystem)
	}
	// 一次调用，且是纯文本的——图片字节不进路由，路由要保持便宜。
	if gen.calls != 1 {
		t.Fatalf("calls = %d", gen.calls)
	}
}

// 账户级问题必须能被路由出来。以前它们全落在 ask 上，然后被「先告诉我是哪个组合」
// 挡掉——而那个要求这类问题本来就满足不了。
func TestRouteRecognizesAnAccountWideQuestion(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"ask_account","portfolio_id":""}`}
	got, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if got.Intent != application.IntentAskAccount {
		t.Fatalf("intent = %q, want ask_account", got.Intent)
	}
}

// 判据是「要把多本账加起来才能答」，不是句子里有没有「一共」。提示词必须把这句写出来，
// 否则「这个组合一共赚了多少」会被读成账户级。
func TestRouterPromptDistinguishesTheTwoAskScopes(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"ask"}`}
	if _, err := NewAssistantRouterWithGenerator(gen).
		Route(context.Background(), routeRequest(), domain.AIConfig{}); err != nil {
		t.Fatalf("Route: %v", err)
	}
	if !strings.Contains(gen.gotUser, "ask_account") {
		t.Fatalf("prompt must offer the account scope: %q", gen.gotUser)
	}
	if !strings.Contains(gen.gotUser, "把多本账加起来") {
		t.Fatalf("prompt must state the test for the account scope: %q", gen.gotUser)
	}
}
