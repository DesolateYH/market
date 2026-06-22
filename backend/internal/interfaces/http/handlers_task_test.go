package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
