package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/application/task"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type fakePortfolioImporter struct {
	gotText string
}

func (f *fakePortfolioImporter) ImportText(_ context.Context, args application.ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error) {
	f.gotText = args.Text
	return domain.PortfolioImportPreview{ID: "preview-text", Engine: domain.ImportEngineText}, nil
}

// importTestRig wires the handler the way main.go does, minus the workers: a
// queued task stays queued, so a test can see what was enqueued without the
// recognition running.
type importTestRig struct {
	router   *gin.Engine
	store    *application.ImportStore
	registry *task.Registry
	importer *fakePortfolioImporter
}

func newImportTestRig(userID string) *importTestRig {
	gin.SetMode(gin.TestMode)
	rig := &importTestRig{
		store:    application.NewImportStore(),
		registry: task.New(task.Config{Workers: 1}),
		importer: &fakePortfolioImporter{},
	}
	handler := NewPortfolioImportHandler(rig.importer, rig.store, rig.registry)
	rig.router = gin.New()
	rig.router.Use(func(c *gin.Context) { c.Set(ctxUserID, userID); c.Next() })
	// The same body cap the real router mounts: without it the rig can pass an
	// upload the production route would kill mid-parse with the wrong message.
	rig.router.POST("/api/portfolio-imports/screenshot", requestSizeLimit(screenshotUploadBodyLimit), handler.UploadScreenshot)
	rig.router.POST("/api/portfolio-imports/text", handler.ImportText)
	rig.router.GET("/api/portfolio-imports/:id", handler.Preview)
	return rig
}

func screenshotUpload(t *testing.T, payload []byte, totalAmount string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "holdings.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatal(err)
	}
	if totalAmount != "" {
		_ = writer.WriteField("total_amount", totalAmount)
	}
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

// A chunked long screenshot: several parts, all named "image", in order.
func chunkedScreenshotUpload(t *testing.T, chunks [][]byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for i, payload := range chunks {
		part, err := writer.CreateFormFile("image", fmt.Sprintf("chunk-%d.jpg", i+1))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

/*
The chunks of one long screenshot arrive together and stay in order.

The client cuts a tall capture before uploading — one full-size canvas is 250MB
of WebView memory it does not have — so an import is several parts named "image".
Order is not cosmetic: the dedupe downstream keeps the first reading of a name,
so a reshuffle would keep whichever amount happened to be read first.
*/
func TestPortfolioImportHandlerAcceptsChunksInOrder(t *testing.T) {
	rig := newImportTestRig("u1")

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, chunkedScreenshotUpload(t, [][]byte{
		[]byte("\xff\xd8\xff first"),
		[]byte("\xff\xd8\xff second"),
		[]byte("\xff\xd8\xff third"),
	}))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d body=%s", rec.Code, rec.Body.String())
	}
	var res struct {
		TaskID   string `json:"task_id"`
		ImportID string `json:"import_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	images, err := rig.store.Images("u1", res.ImportID)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 3 {
		t.Fatalf("expected three chunks parked, got %d", len(images))
	}
	for i, want := range []string{"chunk-1.jpg", "chunk-2.jpg", "chunk-3.jpg"} {
		if images[i].Filename != want {
			t.Fatalf("chunk %d is %q, want %q — the order is the reading order", i, images[i].Filename, want)
		}
	}
}

// The other direction: a broken client posting hundreds of tiny parts would
// otherwise become hundreds of recognition calls against a metered model.
func TestPortfolioImportHandlerRefusesTooManyChunks(t *testing.T) {
	rig := newImportTestRig("u1")

	chunks := make([][]byte, maxImportImages+1)
	for i := range chunks {
		chunks[i] = []byte("\xff\xd8\xff x")
	}
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, chunkedScreenshotUpload(t, chunks))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	// The wording, not just the status: 「请先选择要识别的截图」 to someone who
	// selected thirteen sends them hunting a file they already picked, which is
	// the exact bug d588e10 fixed for the size ceiling.
	if !strings.Contains(rec.Body.String(), fmt.Sprintf("%d", maxImportImages)) {
		t.Fatalf("the answer has to name the limit, got %s", rec.Body.String())
	}
	if tasks := rig.registry.SnapshotFor("u1"); len(tasks) != 0 {
		t.Fatalf("a refused upload must not queue anything, got %+v", tasks)
	}
}

/*
The single-image helper refuses several rather than reading the first.

The assistant's turn reads one screen of a trade confirmation, and it uses this
helper. Silently taking chunk one of five is the failure this whole change is
about: it succeeds, it looks right, and four fifths of the rows are simply not
there.
*/
func TestReadUploadedImageRefusesMoreThanOne(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/one", func(c *gin.Context) {
		if _, ok := readUploadedImage(c); ok {
			c.JSON(http.StatusOK, gin.H{"ok": true})
		}
	})

	req := chunkedScreenshotUpload(t, [][]byte{[]byte("\xff\xd8\xff a"), []byte("\xff\xd8\xff b")})
	req.URL.Path = "/one"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}

	// And one is still one.
	single := chunkedScreenshotUpload(t, [][]byte{[]byte("\xff\xd8\xff a")})
	single.URL.Path = "/one"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, single)
	if rec.Code != http.StatusOK {
		t.Fatalf("a single image must still be accepted, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPortfolioImportHandlerImportText(t *testing.T) {
	rig := newImportTestRig("u1")

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/text",
		strings.NewReader(`{"text":"华夏成长混合 500"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rig.importer.gotText != "华夏成长混合 500" {
		t.Fatalf("unexpected text passed through: %q", rig.importer.gotText)
	}
}

func TestPortfolioImportHandlerRejectsUnparsableTotal(t *testing.T) {
	rig := newImportTestRig("u1")

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, screenshotUpload(t, []byte("png-bytes"), "一万二"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unparsable total, got %d", rec.Code)
	}
}

// The upload answers immediately with a task, because recognition takes minutes
// and no browser can be asked to hold the request open for it.
func TestPortfolioImportHandlerQueuesTheScreenshot(t *testing.T) {
	rig := newImportTestRig("u1")

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, screenshotUpload(t, []byte("png-bytes"), "2477.09"))

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d body=%s", rec.Code, rec.Body.String())
	}
	var res struct {
		TaskID   string `json:"task_id"`
		ImportID string `json:"import_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if res.TaskID == "" || res.ImportID == "" {
		t.Fatalf("expected both ids, got %+v", res)
	}

	// The screenshot is waiting for the worker under that id...
	images, err := rig.store.Images("u1", res.ImportID)
	if err != nil {
		t.Fatalf("expected the image parked in the store: %v", err)
	}
	if len(images) != 1 {
		t.Fatalf("expected one chunk, got %d", len(images))
	}
	if images[0].Filename != "holdings.png" || images[0].ContentType != "image/png" {
		t.Fatalf("unexpected image: %+v", images[0])
	}
	// ...and the task carries the id and the total the user typed in.
	tasks := rig.registry.SnapshotFor("u1")
	if len(tasks) != 1 || tasks[0].Type != task.TypePortfolioImport {
		t.Fatalf("expected one queued import task, got %+v", tasks)
	}
	if tasks[0].ID != res.TaskID {
		t.Fatalf("expected the queued task to be the one reported, got %q", tasks[0].ID)
	}
}

func TestPortfolioImportHandlerRejectsOversizedImage(t *testing.T) {
	rig := newImportTestRig("u1")

	rec := httptest.NewRecorder()
	// One byte over the image limit must be rejected rather than silently truncated.
	rig.router.ServeHTTP(rec, screenshotUpload(t, make([]byte, maxUploadedImageBytes+1), ""))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d body=%s", rec.Code, rec.Body.String())
	}
	if tasks := rig.registry.SnapshotFor("u1"); len(tasks) != 0 {
		t.Fatalf("an oversized upload must not queue anything, got %+v", tasks)
	}
}

// Past the route's own body cap the multipart parse dies mid-read; the answer
// must still name the size, not claim no file was chosen. A real phone
// screenshot hit exactly this on 2026-08-25.
func TestPortfolioImportHandlerNamesTheSizeWhenTheBodyCapKillsTheParse(t *testing.T) {
	rig := newImportTestRig("u1")

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, screenshotUpload(t, make([]byte, screenshotUploadBodyLimit+1), ""))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "MB") {
		t.Fatalf("expected the size in the answer, got %s", rec.Body.String())
	}
}

func TestPortfolioImportHandlerRejectsMissingImage(t *testing.T) {
	rig := newImportTestRig("u1")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
}

// An unsupported format is the user's to fix, so it must come back from the
// upload as a 400 — not later, as a failed task with a vaguer story.
func TestPortfolioImportHandlerRejectsUnsupportedFormatAtTheUpload(t *testing.T) {
	rig := newImportTestRig("u1")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "holdings.gif")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("gif-bytes"))
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a gif, got %d body=%s", rec.Code, rec.Body.String())
	}
	if tasks := rig.registry.SnapshotFor("u1"); len(tasks) != 0 {
		t.Fatalf("a rejected upload must not queue anything, got %+v", tasks)
	}
}

// This is the reload: the page comes back knowing only the import id.
func TestPortfolioImportHandlerServesTheFinishedPreview(t *testing.T) {
	rig := newImportTestRig("u1")
	id := rig.store.Put("u1", application.ImportImage{ContentType: "image/png", Bytes: []byte("png")})
	_ = rig.store.SavePreview(id, domain.PortfolioImportPreview{
		ID:    id,
		Items: []domain.ImportedHoldingPreview{{Name: "华夏成长混合", Amount: 500, RecommendedCode: "000001"}},
	})

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolio-imports/"+id, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var preview domain.PortfolioImportPreview
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	if len(preview.Items) != 1 || preview.Items[0].RecommendedCode != "000001" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
}

// Still running is not the same as gone: a 404 would tell the page to give up on
// an import that is about to succeed.
func TestPortfolioImportHandlerSaysNotReadyWhileRecognizing(t *testing.T) {
	rig := newImportTestRig("u1")
	id := rig.store.Put("u1", application.ImportImage{ContentType: "image/png", Bytes: []byte("png")})

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolio-imports/"+id, nil))

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 while recognition is still running, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPortfolioImportHandlerHidesAnotherAccountsPreview(t *testing.T) {
	rig := newImportTestRig("u2")
	id := rig.store.Put("u1", application.ImportImage{ContentType: "image/png", Bytes: []byte("png")})
	_ = rig.store.SavePreview(id, domain.PortfolioImportPreview{ID: id})

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolio-imports/"+id, nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for another account's import, got %d body=%s", rec.Code, rec.Body.String())
	}
}
