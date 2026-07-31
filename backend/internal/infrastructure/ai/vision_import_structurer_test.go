package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeImageGenerator struct {
	report  string
	err     error
	gotURL  string
	gotUser string
}

func (f *fakeImageGenerator) GenerateFromImage(_ context.Context, _ string, userPrompt string, img application.ImportImage, _ domain.AIConfig) (string, error) {
	f.gotURL = buildImageDataURL(img)
	f.gotUser = userPrompt
	return f.report, f.err
}

func TestVisionImportStructurerParsesJSON(t *testing.T) {
	gen := &fakeImageGenerator{report: `[
		{"name":"鹏华新能源汽车主题混合C","amount":1503.04,"yesterday_gain":-26.25,"holding_gain":-169.32},
		{"name":"中欧医疗创新股票C","amount":974.05}
	]`}
	s := NewVisionImportStructurerWithGenerator(gen)
	got, err := s.StructureImage(context.Background(), application.ImportImage{ContentType: "image/png", Bytes: []byte("png")}, domain.AIConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "鹏华新能源汽车主题混合C" || got[0].Amount != 1503.04 {
		t.Fatalf("unexpected drafts: %+v", got)
	}
	if got[1].Amount != 974.05 {
		t.Fatalf("unexpected second draft: %+v", got[1])
	}
}

func TestVisionImportStructurerToleratesCodeFence(t *testing.T) {
	gen := &fakeImageGenerator{report: "```json\n[{\"name\":\"华夏成长混合\",\"amount\":500}]\n```"}
	s := NewVisionImportStructurerWithGenerator(gen)
	got, err := s.StructureImage(context.Background(), application.ImportImage{Bytes: []byte("png")}, domain.AIConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "华夏成长混合" {
		t.Fatalf("unexpected drafts: %+v", got)
	}
}

func TestVisionImportStructurerRejectsNonJSON(t *testing.T) {
	s := NewVisionImportStructurerWithGenerator(&fakeImageGenerator{report: "抱歉，我看不清这张图"})
	if _, err := s.StructureImage(context.Background(), application.ImportImage{Bytes: []byte("png")}, domain.AIConfig{}); err == nil {
		t.Fatal("expected a parse error")
	}
}

func TestVisionImportStructurerPropagatesGeneratorError(t *testing.T) {
	s := NewVisionImportStructurerWithGenerator(&fakeImageGenerator{err: errors.New("boom")})
	if _, err := s.StructureImage(context.Background(), application.ImportImage{Bytes: []byte("png")}, domain.AIConfig{}); err == nil {
		t.Fatal("expected the generator error to propagate")
	}
}

func TestBuildImageDataURLUsesContentTypeAndBase64(t *testing.T) {
	got := buildImageDataURL(application.ImportImage{ContentType: "image/jpeg", Bytes: []byte("hi")})
	if got != "data:image/jpeg;base64,aGk=" {
		t.Fatalf("unexpected data URL: %q", got)
	}
}

func TestBuildImageDataURLDefaultsToPNG(t *testing.T) {
	got := buildImageDataURL(application.ImportImage{Bytes: []byte("hi")})
	if !strings.HasPrefix(got, "data:image/png;base64,") {
		t.Fatalf("unexpected data URL: %q", got)
	}
}
