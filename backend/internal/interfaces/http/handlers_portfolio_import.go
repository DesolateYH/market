package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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

// maxUploadedImageBytes is the ceiling for one screenshot. 18MB, because the
// binding constraint is nginx's client_max_body_size of 20m, not this service:
// the body limit below needs headroom under nginx, and this needs headroom
// under the body limit. Downstream is safe at this size — a tall screenshot is
// re-cut into per-screen slices before any model sees it.
const maxUploadedImageBytes = 18 << 20

// screenshotUploadBodyLimit caps the whole multipart request on the two routes
// that accept a screenshot. It sits a megabyte ABOVE the image ceiling on
// purpose: when the two were equal, an image at or near the ceiling blew the
// body cap mid-parse — boundary and form fields count too — and the user was
// told "请先选择要识别的截图" about a screenshot they had very much selected.
// With headroom, everything up to the image ceiling parses and the size check
// below answers with the honest sentence.
const screenshotUploadBodyLimit = maxUploadedImageBytes + 1<<20

// maxImportImages caps how many chunks one upload may carry.
//
// The client cuts a tall capture into pieces of roughly six slices each, so a
// twelve-screen screenshot is about five of them; twelve is headroom. The cap is
// here for the other direction — a broken or hostile client posting hundreds of
// tiny parts would otherwise become hundreds of recognition calls.
const maxImportImages = 12

// readUploadedImage pulls a single "image" part out of a multipart request.
//
// Used by the assistant's turn, which is always one screen of a trade
// confirmation. The import endpoint uses readUploadedImages: a long capture
// arrives in chunks, and a helper that answered with the first one would import
// a fifth of someone's holdings without a word.
func readUploadedImage(c *gin.Context) (application.ImportImage, bool) {
	images, ok := readUploadedImages(c)
	if !ok {
		return application.ImportImage{}, false
	}
	if len(images) != 1 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "这里一次只能识别一张截图")
		return application.ImportImage{}, false
	}
	return images[0], true
}

// readUploadedImages pulls every "image" part out of a multipart request, in the
// order they were sent — which is the order they were cut, top to bottom.
//
// The same limit, the same format check and the same wording as the single-image
// path, because to the user it is the same act.
func readUploadedImages(c *gin.Context) ([]application.ImportImage, bool) {
	form, err := c.MultipartForm()
	if err != nil {
		// A body that blew the route cap dies here too, mid-parse. That is a
		// size problem, not a missing file — saying "请先选择" to someone who
		// just picked a 10MB screenshot sends them hunting the wrong bug.
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			// The whole upload, not one picture: a chunked long screenshot is
			// several parts, and telling someone their 18MB image is too big when
			// no single chunk is close to it sends them looking for the wrong file.
			writeError(c, http.StatusRequestEntityTooLarge, "VALIDATION_ERROR",
				fmt.Sprintf("整次上传超过 %dMB 上限，请压缩截图后重试", screenshotUploadBodyLimit>>20))
			return nil, false
		}
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "请先选择要识别的截图")
		return nil, false
	}
	files := form.File["image"]
	if len(files) == 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "请先选择要识别的截图")
		return nil, false
	}
	if len(files) > maxImportImages {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR",
			fmt.Sprintf("一次最多上传 %d 段截图，收到 %d 段", maxImportImages, len(files)))
		return nil, false
	}

	images := make([]application.ImportImage, 0, len(files))
	for _, file := range files {
		contentType := file.Header.Get("Content-Type")
		if contentType == "" || contentType == "application/octet-stream" {
			contentType = detectImageContentTypeFromFilename(file.Filename)
		}
		// Neither of the next two failures is the caller's doing, and neither of
		// their messages was written for anyone but us — a multipart temp file that
		// would not open, a connection that died mid-upload. err.Error() elsewhere in
		// this package forwards a domain sentinel, which the language rule keeps
		// readable; these two forward Go's own wording straight to a Chinese UI.
		opened, err := file.Open()
		if err != nil {
			writeInternalError(c, err)
			return nil, false
		}
		bytes, err := io.ReadAll(io.LimitReader(opened, maxUploadedImageBytes+1))
		opened.Close()
		if err != nil {
			log.Printf("screenshot upload: read body: %v", err)
			writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "截图没有上传完，请重新选择文件再试")
			return nil, false
		}
		if len(bytes) > maxUploadedImageBytes {
			writeError(c, http.StatusRequestEntityTooLarge, "VALIDATION_ERROR",
				fmt.Sprintf("单张截图超过 %dMB 上限，请压缩后重试", maxUploadedImageBytes>>20))
			return nil, false
		}

		image := application.ImportImage{Filename: file.Filename, ContentType: contentType, Bytes: bytes}
		// Checked here rather than left to the worker: a wrong format is the user's to
		// fix, and a failed task is a slower, vaguer way of telling them so.
		if err := application.ValidateImportImage(image); err != nil {
			writePortfolioImportError(c, err)
			return nil, false
		}
		images = append(images, image)
	}
	return images, true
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
	images, ok := readUploadedImages(c)
	if !ok {
		return
	}
	totalAmount := 0.0
	if raw := strings.TrimSpace(c.PostForm("total_amount")); raw != "" {
		parsed, parseErr := strconv.ParseFloat(raw, 64)
		if parseErr != nil || parsed < 0 {
			writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "持仓总额必须是不小于 0 的数字")
			return
		}
		totalAmount = parsed
	}

	if h.store == nil || h.tasks == nil {
		writeError(c, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", "截图导入未启用")
		return
	}

	userID := currentUserID(c)
	importID := h.store.Put(userID, images...)
	taskID, err := h.tasks.EnqueueChecked(task.Spec{
		Type:   task.TypePortfolioImport,
		Label:  "截图导入",
		UserID: userID,
		Import: &task.PortfolioImportSpec{ImportID: importID, TotalAmount: totalAmount},
	})
	if err != nil {
		// Nothing will ever read this screenshot, so do not hold 18MB of it until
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
		writeBindError(c, err)
		return
	}
	if req.TotalAmount < 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "持仓总额必须是不小于 0 的数字")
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
