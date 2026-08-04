package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/application/task"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type PortfolioImportUseCase interface {
	ImportText(ctx context.Context, args application.ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error)
}

type PortfolioImportHandler struct {
	importer PortfolioImportUseCase
	store    *application.ImportStore
	tasks    *task.Registry
}

func NewPortfolioImportHandler(importer PortfolioImportUseCase, store *application.ImportStore, tasks *task.Registry) PortfolioImportHandler {
	return PortfolioImportHandler{importer: importer, store: store, tasks: tasks}
}

// UploadScreenshot parks the picture and queues the recognition, answering with
// the task id.
//
// It used to recognize inline and answer with the preview. Reading a long
// screenshot is a minutes-long job — eleven slices, each its own multimodal
// call — so that request could only ever end one of two ways: the browser gave
// up (nginx logged a 499 at exactly the client timeout, with nothing shown), or
// it was cut short to fit and answered with a fraction of the holdings. Neither
// is a deadline recognition can be made to meet, so nothing waits on it now:
// progress arrives over the task stream, and the preview is collected by id —
// which is also what lets a reload pick the same import back up.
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
	totalAmount := 0.0
	if raw := strings.TrimSpace(c.PostForm("total_amount")); raw != "" {
		parsed, parseErr := strconv.ParseFloat(raw, 64)
		if parseErr != nil || parsed < 0 {
			writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "total_amount must be a non-negative number")
			return
		}
		totalAmount = parsed
	}

	image := application.ImportImage{Filename: file.Filename, ContentType: contentType, Bytes: bytes}
	// Checked here rather than left to the worker: a wrong format is the user's
	// to fix, and a failed task is a slower, vaguer way of telling them so.
	if err := application.ValidateImportImage(image); err != nil {
		writePortfolioImportError(c, err)
		return
	}
	if h.store == nil || h.tasks == nil {
		writeError(c, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", "截图导入未启用")
		return
	}

	userID := currentUserID(c)
	importID := h.store.Put(userID, image)
	taskID, err := h.tasks.EnqueueChecked(task.Spec{
		Type:   task.TypePortfolioImport,
		Label:  "截图导入",
		UserID: userID,
		Import: &task.PortfolioImportSpec{ImportID: importID, TotalAmount: totalAmount},
	})
	if err != nil {
		// Nothing will ever read this screenshot, so do not hold 8MB of it until
		// the entry expires.
		h.store.Drop(importID)
		writeTaskEnqueueError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": taskID, "import_id": importID})
}

// Preview returns a finished recognition. The page asks for it when its task
// reports success, including on the first render after a reload.
func (h PortfolioImportHandler) Preview(c *gin.Context) {
	if h.store == nil {
		writeError(c, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", "截图导入未启用")
		return
	}
	preview, err := h.store.Preview(currentUserID(c), c.Param("id"))
	switch {
	case errors.Is(err, application.ErrImportNotReady):
		// Not the same as "gone": the page keeps following its task.
		writeError(c, http.StatusConflict, "IMPORT_NOT_READY", err.Error())
		return
	case errors.Is(err, application.ErrImportNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	case err != nil:
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

type importTextRequest struct {
	Text        string  `json:"text"`
	TotalAmount float64 `json:"total_amount"`
}

func (h PortfolioImportHandler) ImportText(c *gin.Context) {
	var req importTextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if req.TotalAmount < 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "total_amount must be a non-negative number")
		return
	}
	preview, err := h.importer.ImportText(c.Request.Context(), application.ImportPortfolioTextArgs{
		UserID:      currentUserID(c),
		Text:        req.Text,
		TotalAmount: req.TotalAmount,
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
