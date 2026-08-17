package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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

// The routes above run with no auth middleware, so drive the identity directly:
// currentUserID reads the value RequireAuth would have set.
func taskRouterAs(reg *task.Registry, userID string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set(ctxUserID, userID); c.Next() })
	h := NewTaskHandler(reg, nil)
	g := r.Group("/api")
	g.GET("/tasks", h.List)
	g.POST("/tasks/:id/cancel", h.Cancel)
	g.POST("/tasks/:id/retry", h.Retry)
	g.DELETE("/tasks/:id", h.Clear)
	g.POST("/tasks/clear-finished", h.ClearFinished)
	return r
}

func TestTaskRoutesRefuseAnotherUsersTask(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	reg := task.New(task.Config{
		Workers: 2,
		Executors: task.Executors{
			QuickAnalysis: func(ctx context.Context, _ string, _ task.QuickAnalysisSpec, _ func(domain.AnalysisProgress)) (string, error) {
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-release:
					return "run", nil
				}
			},
		},
	})
	reg.Start()
	defer reg.Stop()

	theirs, err := reg.EnqueueChecked(task.Spec{
		Type: task.TypeQuickAnalysis, UserID: "u-owner", Quick: &task.QuickAnalysisSpec{},
	})
	if err != nil {
		t.Fatal(err)
	}

	intruder := taskRouterAs(reg, "u-intruder")

	// The list must not mention it at all.
	rec := httptest.NewRecorder()
	intruder.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))
	if strings.Contains(rec.Body.String(), theirs) || strings.Contains(rec.Body.String(), "u-owner") {
		t.Fatalf("another user's tasks are listed: %s", rec.Body.String())
	}

	// Cancel / retry / clear must all 404 rather than act.
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodPost, "/api/tasks/" + theirs + "/cancel"},
		{http.MethodPost, "/api/tasks/" + theirs + "/retry"},
		{http.MethodDelete, "/api/tasks/" + theirs},
	} {
		rec := httptest.NewRecorder()
		intruder.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s answered %d for another user's task, want 404", tc.method, tc.path, rec.Code)
		}
	}

	// And it is still running, untouched.
	for _, v := range reg.SnapshotFor("u-owner") {
		if v.ID == theirs && v.Status == task.StatusCanceled {
			t.Fatal("the task was canceled by someone who does not own it")
		}
	}

	// The owner can still cancel their own.
	owner := taskRouterAs(reg, "u-owner")
	rec = httptest.NewRecorder()
	owner.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/tasks/"+theirs+"/cancel", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("the owner got %d cancelling their own task", rec.Code)
	}
}

// Debate mode costs three model calls. A typo in the mode must be refused, not
// silently answered with the cheaper analysis under the more expensive label.
func TestEnqueuePortfolioAnalysisRejectsAnUnknownMode(t *testing.T) {
	registry := task.New(task.Config{Workers: 1})
	registry.Start()
	t.Cleanup(registry.Stop)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze/async",
		strings.NewReader(`{"mode":"deep"}`))
	req.Header.Set("Content-Type", "application/json")
	newTaskTestRouter(registry).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未知模式应 400，得到 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestEnqueuePortfolioAnalysisDefaultsToStandardWithoutABody(t *testing.T) {
	// The executor runs on a worker goroutine and this test polls from its own,
	// so the recorded mode needs a lock: without one -race reports the write
	// against the read in the wait loop below. The double has to follow the
	// concurrency the production code actually has.
	var mu sync.Mutex
	var gotMode domain.AnalysisMode
	observed := func() domain.AnalysisMode {
		mu.Lock()
		defer mu.Unlock()
		return gotMode
	}
	registry := task.New(task.Config{
		Workers: 1,
		Executors: task.Executors{
			PortfolioAnalysis: func(_ context.Context, _, _ string, mode domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
				mu.Lock()
				gotMode = mode
				mu.Unlock()
				return "run-1", nil
			},
		},
	})
	registry.Start()
	t.Cleanup(registry.Stop)

	rec := httptest.NewRecorder()
	newTaskTestRouter(registry).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze/async", nil))

	if rec.Code != http.StatusAccepted {
		t.Fatalf("期望 202，得到 %d: %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	for observed() == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if observed() != domain.AnalysisModeStandard {
		t.Fatalf("默认应为 standard，得到 %q", observed())
	}
}
