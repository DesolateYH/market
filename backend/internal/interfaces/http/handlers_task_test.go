package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application/task"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

func newTaskTestRouter(reg *task.Registry) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewTaskHandler(reg, nil) // settings nil: portfolio/recommendation enqueue don't need it
	g := r.Group("/api")
	g.POST("/portfolios/:id/analyze/async", h.EnqueuePortfolioAnalysis)
	g.GET("/tasks", h.List)
	g.POST("/tasks/:id/cancel", h.Cancel)
	return r
}

func TestEnqueuePortfolioAnalysisReturnsTaskID(t *testing.T) {
	reg := task.New(task.Config{Workers: 1, Executors: task.Executors{
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			return "run1", nil
		},
	}})
	reg.Start()
	defer reg.Stop()

	r := newTaskTestRouter(reg)
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze/async", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", w.Code)
	}
	var body struct {
		TaskID string `json:"task_id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.TaskID == "" {
		t.Fatal("missing task_id")
	}
}

func TestTaskStreamEmitsSnapshotAndTaskEvents(t *testing.T) {
	release := make(chan struct{})
	reg := task.New(task.Config{Workers: 1, Executors: task.Executors{
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			<-release
			return "run1", nil
		},
	}})
	reg.Start()
	defer reg.Stop()
	id := reg.Enqueue(task.Spec{Type: task.TypePortfolioAnalysis, PortfolioID: "p1", Label: "组合分析"})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewTaskHandler(reg, nil)
	r.GET("/api/tasks/stream", h.Stream)

	srv := httptest.NewServer(r)
	defer srv.Close()

	// Issue a real streaming request. The body is read from a single goroutine
	// below, so there is no shared buffer racing with the SSE handler.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/tasks/stream", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()

	// A single dedicated goroutine owns the scanner and pushes every line into
	// `lines`. Nothing else ever touches the scanner, so there is never more than
	// one in-flight Scan — bufio.Scanner is not safe for concurrent use, and the
	// previous version spawned a fresh Scan goroutine per waitFor iteration which
	// could overlap with a leaked one after a timeout (data race + dropped lines).
	scanner := bufio.NewScanner(resp.Body)
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()

	// waitFor consumes lines until the accumulator contains sub. Each call gets
	// its own fresh deadline so a slow phase can't starve a later one (the old
	// single shared 2s budget made the final wait flaky on a slow machine).
	var acc strings.Builder
	waitFor := func(sub string) {
		if strings.Contains(acc.String(), sub) {
			return
		}
		deadline := time.After(2 * time.Second)
		for {
			select {
			case <-deadline:
				t.Fatalf("stream missing %q; got: %s", sub, acc.String())
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("stream closed before %q; got: %s", sub, acc.String())
				}
				acc.WriteString(line)
				acc.WriteByte('\n')
				if strings.Contains(acc.String(), sub) {
					return
				}
			}
		}
	}

	waitFor("snapshot")
	waitFor(id)
	close(release)
	waitFor(`"status":"succeeded"`)
}
