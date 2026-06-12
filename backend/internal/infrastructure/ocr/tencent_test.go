package ocr

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeTencentClient struct {
	lines []string
	err   error
}

func (f fakeTencentClient) GeneralBasicOCR(context.Context, string) ([]string, error) {
	return f.lines, f.err
}

func TestTencentRecognizerDelegatesToClient(t *testing.T) {
	r := NewTencentRecognizerWithClient(fakeTencentClient{lines: []string{"金额", "1,503.04"}})
	lines, err := r.Recognize(context.Background(), application.RecognizeImageArgs{
		Image:  application.ImportImage{ContentType: "image/png", Bytes: []byte("png")},
		Config: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[1] != "1,503.04" {
		t.Fatalf("unexpected lines: %+v", lines)
	}
}

func TestTencentRecognizerWrapsClientError(t *testing.T) {
	r := NewTencentRecognizerWithClient(fakeTencentClient{err: errors.New("remote failed")})
	_, err := r.Recognize(context.Background(), application.RecognizeImageArgs{
		Image:  application.ImportImage{ContentType: "image/jpeg", Bytes: []byte("jpg")},
		Config: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
