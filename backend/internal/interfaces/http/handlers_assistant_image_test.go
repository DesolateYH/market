package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
)

func (f *fakeAssistantUC) TurnWithImage(
	_ context.Context, _ string, cmd application.AssistantTurnImageCommand,
) (application.AssistantTurnResult, error) {
	f.gotImageTurn = cmd
	return f.turnResult, f.turnErr
}

func multipartTurn(t *testing.T, fields map[string]string, filename string, content []byte) (*http.Request, error) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return nil, err
		}
	}
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(content); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/turn", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req, nil
}

// pngBytes is a real 1x1 PNG: ValidateImportImage sniffs the content, so a file
// named .png full of "x" is not enough.
var pngBytes = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func TestAssistantTurnAcceptsAnImage(t *testing.T) {
	uc := &fakeAssistantUC{turnResult: application.AssistantTurnResult{
		Reply: "正在识别", TaskID: "t1", ImportID: "i1",
	}}
	req, err := multipartTurn(t, map[string]string{
		"message":      "这是我的持仓",
		"portfolio_id": "p1",
		"intent":       "add_trade",
		"history":      `[{"role":"user","content":"你好"}]`,
	}, "holdings.png", pngBytes)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	rec := httptest.NewRecorder()
	assistantRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := uc.gotImageTurn
	if len(got.Image.Bytes) == 0 || got.Message != "这是我的持仓" || got.CurrentPortfolioID != "p1" {
		t.Fatalf("cmd = %+v", got)
	}
	// 那个切换靠这个字段传下去。
	if got.Intent != "add_trade" {
		t.Fatalf("intent = %q", got.Intent)
	}
	if len(got.History) != 1 || got.History[0].Content != "你好" {
		t.Fatalf("history = %+v", got.History)
	}
}

// 不是图片就别排任务：让用户当场知道，而不是等一个注定失败的任务。
func TestAssistantTurnRefusesSomethingThatIsNotAnImage(t *testing.T) {
	uc := &fakeAssistantUC{}
	req, err := multipartTurn(t, nil, "notes.txt", []byte("这不是图片"))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	rec := httptest.NewRecorder()
	assistantRouter(uc).ServeHTTP(rec, req)

	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("status=%d, want a 4xx", rec.Code)
	}
}

// 坏掉的 history 不该把整轮变成 500。
func TestAssistantTurnRejectsUnreadableHistory(t *testing.T) {
	uc := &fakeAssistantUC{}
	req, err := multipartTurn(t, map[string]string{"history": "not json"}, "a.png", pngBytes)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	rec := httptest.NewRecorder()
	assistantRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}
