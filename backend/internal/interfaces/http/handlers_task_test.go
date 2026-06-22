package httpapi

import (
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

func timeAfter(sec int) <-chan time.Time { return time.After(time.Duration(sec) * time.Second) }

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
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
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
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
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

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/stream", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { r.ServeHTTP(w, req); close(done) }()

	// allow the snapshot + a couple events to flush, then finish the task and stop.
	// (helper polls w.Body for the task id; close release so the run completes.)
	waitForBody := func(sub string) {
		dl := timeAfter(2)
		for {
			if strings.Contains(w.Body.String(), sub) {
				return
			}
			select {
			case <-dl:
				t.Fatalf("stream missing %q; got: %s", sub, w.Body.String())
			default:
			}
		}
	}
	waitForBody("snapshot")
	waitForBody(id)
	close(release)
	waitForBody(`"status":"succeeded"`)
	cancel()
	<-done
}
