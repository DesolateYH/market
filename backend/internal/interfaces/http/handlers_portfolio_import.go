package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type PortfolioImportUseCase interface {
	ImportScreenshot(ctx context.Context, args application.ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error)
}

type PortfolioImportHandler struct {
	importer PortfolioImportUseCase
}

func NewPortfolioImportHandler(importer PortfolioImportUseCase) PortfolioImportHandler {
	return PortfolioImportHandler{importer: importer}
}

func (h PortfolioImportHandler) UploadScreenshot(c *gin.Context) {
	file, err := c.FormFile("image")
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "image is required")
		return
	}
	contentType := file.Header.Get("Content-Type")
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = detectImageContentTypeFromFilename(file.Filename)
	}
	opened, err := file.Open()
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	defer opened.Close()

	const maxImageBytes = 8 << 20
	bytes, err := io.ReadAll(io.LimitReader(opened, maxImageBytes+1))
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if len(bytes) > maxImageBytes {
		writeError(c, http.StatusRequestEntityTooLarge, "VALIDATION_ERROR", "image exceeds 8MB limit")
		return
	}
	preview, err := h.importer.ImportScreenshot(c.Request.Context(), application.ImportPortfolioScreenshotArgs{
		UserID: currentUserID(c),
		Image:  application.ImportImage{Filename: file.Filename, ContentType: contentType, Bytes: bytes},
	})
	if err != nil {
		writePortfolioImportError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func writePortfolioImportError(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrInvalidHolding) || errors.Is(err, domain.ErrInvalidOCRConfig) {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", err.Error())
}

func detectImageContentTypeFromFilename(filename string) string {
	switch strings.ToLower(path.Ext(filename)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	default:
		return "application/octet-stream"
	}
}
