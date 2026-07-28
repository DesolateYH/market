package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type ScheduleUseCase interface {
	Create(ctx context.Context, userID string, cmd application.CreateScheduleCommand) (string, error)
	Get(ctx context.Context, userID, id string) (domain.ScheduledJob, error)
	List(ctx context.Context, userID string) ([]domain.ScheduledJob, error)
	Update(ctx context.Context, userID, id string, cmd application.UpdateScheduleCommand) error
	Enable(ctx context.Context, userID, id string) error
	Disable(ctx context.Context, userID, id string) error
	Delete(ctx context.Context, userID, id string) error
	RunNow(ctx context.Context, userID, id string) error
}

// JobRunReader reads execution history for a job.
type JobRunReader interface {
	ListByJob(ctx context.Context, jobID string, limit int) ([]domain.JobRun, error)
}

type ScheduleHandler struct {
	schedules ScheduleUseCase
	jobRuns   JobRunReader
	// background is the process-lifetime context detached "run now" work uses,
	// so shutdown can cancel it instead of letting it write into a closing DB.
	background context.Context
}

func NewScheduleHandler(s ScheduleUseCase, j JobRunReader) ScheduleHandler {
	return ScheduleHandler{schedules: s, jobRuns: j}
}

// WithBackground returns a copy whose detached work runs on ctx.
func (h ScheduleHandler) WithBackground(ctx context.Context) ScheduleHandler {
	h.background = ctx
	return h
}

type schedulePayload struct {
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	CronExpr string          `json:"cron_expr"`
	Payload  json.RawMessage `json:"payload"`
	Enabled  bool            `json:"enabled"`
}

func (h ScheduleHandler) List(c *gin.Context) {
	jobs, err := h.schedules.List(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, jobs)
}

func (h ScheduleHandler) Create(c *gin.Context) {
	var req schedulePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	id, err := h.schedules.Create(c.Request.Context(), currentUserID(c), application.CreateScheduleCommand{
		Name: req.Name, Kind: domain.JobKind(req.Kind), CronExpr: req.CronExpr, Payload: req.Payload, Enabled: req.Enabled,
	})
	if err != nil {
		writeScheduleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h ScheduleHandler) Get(c *gin.Context) {
	job, err := h.schedules.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeScheduleError(c, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h ScheduleHandler) Update(c *gin.Context) {
	var req schedulePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	err := h.schedules.Update(c.Request.Context(), currentUserID(c), c.Param("id"), application.UpdateScheduleCommand{
		Name: req.Name, Kind: domain.JobKind(req.Kind), CronExpr: req.CronExpr, Payload: req.Payload, Enabled: req.Enabled,
	})
	if err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ScheduleHandler) Enable(c *gin.Context) {
	if err := h.schedules.Enable(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ScheduleHandler) Disable(c *gin.Context) {
	if err := h.schedules.Disable(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h ScheduleHandler) Delete(c *gin.Context) {
	if err := h.schedules.Delete(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RunNow triggers one immediate execution. Ownership is checked synchronously
// (so an unknown job is a 404), then the job runs in the background: handlers
// like the AI analysis take far longer than an HTTP request should. The outcome
// lands in the job's run history.
func (h ScheduleHandler) RunNow(c *gin.Context) {
	userID := currentUserID(c)
	id := c.Param("id")
	if _, err := h.schedules.Get(c.Request.Context(), userID, id); err != nil {
		writeScheduleError(c, err)
		return
	}
	// Not context.Background(): the request has already returned 202, so this
	// goroutine is in none of the shutdown wait sets — a manual 运行一次 in
	// flight during a deploy would have its writes fail against a closed DB
	// handle, leaving a job_run stuck at 'running' forever. h.background is
	// cancelled at the start of shutdown.
	go func() {
		if err := h.schedules.RunNow(h.backgroundCtx(), userID, id); err != nil {
			log.Printf("schedule run now %s: %v", id, err)
		}
	}()
	c.Status(http.StatusAccepted)
}

// backgroundCtx is the process-lifetime context detached work runs on. Falls
// back to Background when the handler was built without one (tests).
func (h ScheduleHandler) backgroundCtx() context.Context {
	if h.background != nil {
		return h.background
	}
	return context.Background()
}

func (h ScheduleHandler) ListRuns(c *gin.Context) {
	// job_run is a child table without its own user_id; verify the parent job is
	// owned by the requester before exposing its run history.
	if _, err := h.schedules.Get(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		writeScheduleError(c, err)
		return
	}
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.jobRuns.ListByJob(c.Request.Context(), c.Param("id"), limit)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

// writeScheduleError maps not-found to 404, schedule validation to 400, else 500.
// The service passes the repository's ErrNotFound through unchanged (the
// application.ErrScheduleNotFound sentinel is only produced by test fakes), so
// both must map to 404 — mirroring writePortfolioError.
func writeScheduleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrScheduleNotFound), errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidSchedule):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeInternalError(c, err)
	}
}
