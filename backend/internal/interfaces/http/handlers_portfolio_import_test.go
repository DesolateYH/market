package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type fakePortfolioImporter struct {
	got application.ImportImage
}

func (f *fakePortfolioImporter) ImportScreenshot(_ context.Context, args application.ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	f.got = args.Image
	return domain.PortfolioImportPreview{
		ID: "preview-1",
		Items: []domain.ImportedHoldingPreview{{
			Name: "鹏华新能源汽车主题混合C", Amount: 1503.04, RecommendedCode: "016067",
		}},
		OCRProvider: "tencent_cloud",
	}, nil
}

func TestPortfolioImportHandlerUploadScreenshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	importer := &fakePortfolioImporter{}
	router := gin.New()
	handler := NewPortfolioImportHandler(importer)
	router.POST("/api/portfolio-imports/screenshot", handler.UploadScreenshot)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "holdings.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("png-bytes"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if importer.got.Filename != "holdings.png" || importer.got.ContentType != "image/png" {
		t.Fatalf("unexpected image: %+v", importer.got)
	}
}

func TestPortfolioImportHandlerRejectsMissingImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewPortfolioImportHandler(&fakePortfolioImporter{})
	router.POST("/api/portfolio-imports/screenshot", handler.UploadScreenshot)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}
