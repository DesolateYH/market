package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type stubImageGenerator struct {
	out       string
	err       error
	gotSystem string
	gotUser   string
	gotImage  application.ImportImage
}

func (s *stubImageGenerator) GenerateFromImage(
	_ context.Context, systemPrompt, userPrompt string, img application.ImportImage, _ domain.AIConfig,
) (string, error) {
	s.gotSystem, s.gotUser, s.gotImage = systemPrompt, userPrompt, img
	return s.out, s.err
}

func imageRequest() application.AssistantImageRequest {
	return application.AssistantImageRequest{
		Image: application.ImportImage{Filename: "a.png", ContentType: "image/png", Bytes: []byte("x")},
		Note:  "这是今天的成交",
		Today: "2026-08-20",
	}
}

// 一张成交截图上可能好几笔，每笔都要出来，不能只认第一行。
func TestTradesFromImageReadsEveryRow(t *testing.T) {
	gen := &stubImageGenerator{out: `[
      {"code":"110022","name":"易方达消费","side":"buy","trade_date":"2026-08-20","amount":1000,"shares":250.5,"fee":1.5},
      {"code":"005827","side":"sell","trade_date":"2026-08-20","amount":2000}
    ]`}
	trades, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{})
	if err != nil {
		t.Fatalf("TradesFromImage: %v", err)
	}
	if len(trades) != 2 {
		t.Fatalf("got %d trades, want 2", len(trades))
	}
	if trades[0].Code != "110022" || trades[0].Side != domain.TradeSideBuy || trades[0].Amount != 1000 {
		t.Fatalf("first trade = %+v", trades[0])
	}
	if trades[0].Shares == nil || *trades[0].Shares != 250.5 {
		t.Fatalf("shares = %v", trades[0].Shares)
	}
	// 第二笔没写份额：nil 而不是 0，账本把缺份额当未知处理。
	if trades[1].Shares != nil {
		t.Fatalf("shares = %v, want nil for a row that did not state one", trades[1].Shares)
	}
}

// 模型不许自己猜今天几号，否则截图上的「今天」会落到错的日期。
func TestTradesFromImageTellsTheModelTodaysDate(t *testing.T) {
	gen := &stubImageGenerator{out: "[]"}
	if _, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{}); err != nil {
		t.Fatalf("TradesFromImage: %v", err)
	}
	if !strings.Contains(gen.gotUser, "2026-08-20") {
		t.Fatalf("prompt does not carry today: %q", gen.gotUser)
	}
	// 用户随图打的字是最强的线索，也要给模型。
	if !strings.Contains(gen.gotUser, "这是今天的成交") {
		t.Fatalf("prompt does not carry the note: %q", gen.gotUser)
	}
	if !strings.Contains(gen.gotSystem, "只输出 JSON") {
		t.Fatalf("system prompt = %q", gen.gotSystem)
	}
}

// 认不出来就是认不出来：空数组，不许编一笔。
func TestTradesFromImageReturnsNothingRatherThanInventing(t *testing.T) {
	gen := &stubImageGenerator{out: "[]"}
	trades, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{})
	if err != nil || len(trades) != 0 {
		t.Fatalf("trades=%v err=%v", trades, err)
	}
}

// 半个 JSON 不能变成半笔流水：整个丢掉。
func TestTradesFromImageRefusesUnparsableOutput(t *testing.T) {
	gen := &stubImageGenerator{out: `[{"code":"110022",`}
	if _, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("want an error for output that does not parse")
	}
}

func TestTradesFromImagePassesTheProviderErrorUp(t *testing.T) {
	gen := &stubImageGenerator{err: errors.New("upstream down")}
	if _, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("want the provider error, not a silent empty result")
	}
}

// 没有图就不该发起一次调用。
func TestTradesFromImageSkipsAnEmptyImage(t *testing.T) {
	gen := &stubImageGenerator{out: "[]"}
	req := imageRequest()
	req.Image.Bytes = nil
	trades, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), req, domain.AIConfig{})
	if err != nil || len(trades) != 0 {
		t.Fatalf("trades=%v err=%v", trades, err)
	}
	if gen.gotUser != "" {
		t.Fatal("called the model with no image")
	}
}
