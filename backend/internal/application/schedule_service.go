package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"strings"
	"time"

	"market-backend/internal/domain"
)

// ErrScheduleNotFound mirrors the repository's not-found at the application layer.
var ErrScheduleNotFound = errors.New("定时任务不存在或已被删除")

// ScheduleRepo is the persistence port for scheduled jobs.
type ScheduleRepo interface {
	Create(ctx context.Context, job domain.ScheduledJob) (string, error)
	Get(ctx context.Context, userID, id string) (domain.ScheduledJob, error)
	// GetForExecution loads a job by id with no user scoping, for the cron path
	// which runs without an HTTP user context. The job carries its owner via UserID.
	GetForExecution(ctx context.Context, id string) (domain.ScheduledJob, error)
	List(ctx context.Context, userID string) ([]domain.ScheduledJob, error)
	// LoadAllEnabled lists every enabled job across all users (startup load).
	LoadAllEnabled(ctx context.Context) ([]domain.ScheduledJob, error)
	Update(ctx context.Context, userID string, job domain.ScheduledJob) error
	SetEnabled(ctx context.Context, userID, id string, enabled bool) error
	MarkRan(ctx context.Context, id string, lastRunAt, nextRunAt int64) error
	Delete(ctx context.Context, userID, id string) error
}

// JobRunRepo records executions.
type JobRunRepo interface {
	Create(ctx context.Context, jobID string) (string, error)
	Finish(ctx context.Context, id string, status domain.JobRunStatus, log string) error
}

// CronManager is the scheduling port (the real scheduler.Manager satisfies it).
type CronManager interface {
	Schedule(id, expr string, fn func()) error
	Unschedule(id string)
	Validate(expr string) error
	NextRun(expr string) (time.Time, error)
}

// JobHandler executes one occurrence of a job kind and returns a short line
// describing what it produced (empty means "ok"), which lands in the run log.
type JobHandler func(ctx context.Context, job domain.ScheduledJob) (string, error)

type ScheduleServiceArgs struct {
	Schedules ScheduleRepo
	JobRuns   JobRunRepo
	Cron      CronManager
	// Optional: lets the user know when a job retires itself. Without it the
	// only trace is a line in the run history nobody reads until they wonder
	// why the weekly report stopped arriving.
	Notifications Dispatcher
}

type ScheduleService struct {
	schedules     ScheduleRepo
	jobRuns       JobRunRepo
	cron          CronManager
	handlers      map[domain.JobKind]JobHandler
	notifications Dispatcher
}

func NewScheduleService(args ScheduleServiceArgs) *ScheduleService {
	return &ScheduleService{
		schedules:     args.Schedules,
		jobRuns:       args.JobRuns,
		cron:          args.Cron,
		handlers:      make(map[domain.JobKind]JobHandler),
		notifications: args.Notifications,
	}
}

// RegisterHandler wires a handler for a job kind. Called once per kind at startup.
func (s *ScheduleService) RegisterHandler(kind domain.JobKind, handler JobHandler) {
	s.handlers[kind] = handler
}

type CreateScheduleCommand struct {
	Name     string
	Kind     domain.JobKind
	CronExpr string
	Payload  json.RawMessage
	Enabled  bool
}

type UpdateScheduleCommand struct {
	Name     string
	Kind     domain.JobKind
	CronExpr string
	Payload  json.RawMessage
	Enabled  bool
}

func (s *ScheduleService) validate(name string, kind domain.JobKind, cronExpr string) error {
	if err := domain.ValidateScheduledJob(name, kind); err != nil {
		return err
	}
	if err := s.cron.Validate(cronExpr); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalidSchedule, err)
	}
	return nil
}

func (s *ScheduleService) Create(ctx context.Context, userID string, cmd CreateScheduleCommand) (string, error) {
	if err := s.validate(cmd.Name, cmd.Kind, cmd.CronExpr); err != nil {
		return "", err
	}
	id, err := s.schedules.Create(ctx, domain.ScheduledJob{
		UserID: userID, Name: cmd.Name, Kind: cmd.Kind, CronExpr: cmd.CronExpr, Payload: cmd.Payload, Enabled: cmd.Enabled,
	})
	if err != nil {
		return "", err
	}
	if cmd.Enabled {
		if err := s.scheduleInCron(id, cmd.CronExpr); err != nil {
			// Roll back the row so we never leave an enabled job that isn't scheduled.
			_ = s.schedules.Delete(ctx, userID, id)
			return "", err
		}
	}
	return id, nil
}

func (s *ScheduleService) Get(ctx context.Context, userID, id string) (domain.ScheduledJob, error) {
	return s.schedules.Get(ctx, userID, id)
}

func (s *ScheduleService) List(ctx context.Context, userID string) ([]domain.ScheduledJob, error) {
	jobs, err := s.schedules.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.markRunHealth(ctx, userID, jobs), nil
}

// JobRunHealthReader summarises recent run outcomes per job in one query
// (repository.JobRunRepository). Optional: without it the list reports no outcome
// rather than inventing a healthy one.
type JobRunHealthReader interface {
	RecentRunHealthByJob(ctx context.Context, userID string) (map[string]domain.JobRunHealth, error)
}

// markRunHealth fills in how each job has been doing.
//
// Context on a page whose job is to list the schedules, so a failed lookup leaves
// them on screen without it. Absent is the right answer there: a job silently
// reported as having no outcome reads as "never run", which the list already
// distinguishes, while a fabricated 成功 would be a claim.
func (s *ScheduleService) markRunHealth(ctx context.Context, userID string, jobs []domain.ScheduledJob) []domain.ScheduledJob {
	reader, ok := s.schedules.(JobRunHealthReader)
	if !ok {
		return jobs
	}
	health, err := reader.RecentRunHealthByJob(ctx, userID)
	if err != nil {
		log.Printf("schedules: run health for %s: %v", userID, err)
		return jobs
	}
	for i := range jobs {
		if h, found := health[jobs[i].ID]; found {
			jobs[i].LastRunStatus, jobs[i].LastRunStreak = h.Status, h.Streak
		}
	}
	return jobs
}

func (s *ScheduleService) Update(ctx context.Context, userID, id string, cmd UpdateScheduleCommand) error {
	if err := s.validate(cmd.Name, cmd.Kind, cmd.CronExpr); err != nil {
		return err
	}
	if err := s.schedules.Update(ctx, userID, domain.ScheduledJob{
		ID: id, Name: cmd.Name, Kind: cmd.Kind, CronExpr: cmd.CronExpr, Payload: cmd.Payload, Enabled: cmd.Enabled,
	}); err != nil {
		return err
	}
	// Re-sync cron: always unschedule, then (re)schedule only if enabled.
	s.cron.Unschedule(id)
	if cmd.Enabled {
		return s.scheduleInCron(id, cmd.CronExpr)
	}
	return nil
}

func (s *ScheduleService) Enable(ctx context.Context, userID, id string) error {
	job, err := s.schedules.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := s.schedules.SetEnabled(ctx, userID, id, true); err != nil {
		return err
	}
	return s.scheduleInCron(id, job.CronExpr)
}

func (s *ScheduleService) Disable(ctx context.Context, userID, id string) error {
	if err := s.schedules.SetEnabled(ctx, userID, id, false); err != nil {
		return err
	}
	s.cron.Unschedule(id)
	return nil
}

func (s *ScheduleService) Delete(ctx context.Context, userID, id string) error {
	if err := s.schedules.Delete(ctx, userID, id); err != nil {
		return err
	}
	s.cron.Unschedule(id)
	return nil
}

// LoadAll schedules every enabled job. Call once at startup before Start().
func (s *ScheduleService) LoadAll(ctx context.Context) error {
	jobs, err := s.schedules.LoadAllEnabled(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if err := s.scheduleInCron(job.ID, job.CronExpr); err != nil {
			return err
		}
	}
	return nil
}

func (s *ScheduleService) scheduleInCron(id, expr string) error {
	return s.cron.Schedule(id, expr, func() {
		s.executeJob(context.Background(), id)
	})
}

// RunNow executes one occurrence immediately, even when the job is disabled —
// the point is to try a schedule out without waiting for its next tick. The
// execution is recorded exactly like a cron tick, so a missing handler or a
// handler error shows up in the job's run history rather than in this error.
func (s *ScheduleService) RunNow(ctx context.Context, userID, id string) error {
	job, err := s.schedules.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	s.runJob(ctx, job)
	return nil
}

// executeJob is invoked by the cron closure on each tick.
func (s *ScheduleService) executeJob(ctx context.Context, jobID string) {
	job, err := s.schedules.GetForExecution(ctx, jobID)
	if err != nil {
		return // job vanished; nothing to do
	}
	if !job.Enabled {
		return
	}
	s.runJob(ctx, job)
}

// ErrJobTargetGone marks a failure a retry cannot fix: whatever the job points
// at (a portfolio, a template) no longer exists. Deleting a portfolio cascades
// its alert rules away but leaves the schedules that target it, and those would
// otherwise fail on every tick forever.
var ErrJobTargetGone = errors.New("任务的目标已不存在")

// ErrJobSkipped marks a run that deliberately did nothing. Unlike ErrJobTargetGone
// the schedule stays enabled: the condition is reversible, and disabling would
// mean un-archiving a book silently left its schedules off.
var ErrJobSkipped = errors.New("本次跳过")

// PortfolioGetter reads one book (repository.PortfolioRepository).
type PortfolioGetter interface {
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
}

// SkipIfArchived stops a scheduled job whose book has been retired.
//
// Archiving already drops a book out of the hourly sweeps, but a schedule is
// driven by cron rather than by that sweep — so an archived book went on paying
// for an AI analysis every morning forever. A read failure is not a skip: the job
// runs and fails on its own terms rather than being quietly cancelled by a
// transient database error.
func SkipIfArchived(ctx context.Context, books PortfolioGetter, userID, portfolioID string) error {
	portfolio, err := books.Get(ctx, userID, portfolioID)
	if err != nil || !portfolio.Archived() {
		return nil
	}
	return fmt.Errorf("%w：组合「%s」已归档，取消归档后会自动恢复", ErrJobSkipped, portfolio.Name)
}

// runJob records a job_run, dispatches by kind to the registered handler, then
// finishes the run and updates the schedule's last/next run timestamps.
func (s *ScheduleService) runJob(ctx context.Context, job domain.ScheduledJob) {
	jobID := job.ID
	runID, err := s.jobRuns.Create(ctx, jobID)
	if err != nil {
		return
	}

	handler, ok := s.handlers[job.Kind]
	if !ok {
		_ = s.jobRuns.Finish(ctx, runID, domain.JobRunStatusFailed, fmt.Sprintf("no handler for kind %q", job.Kind))
		return
	}
	// Defense-in-depth: a job must have an owner so its handler runs as that user.
	// All creation paths set it, but the column default is empty — fail loudly
	// rather than silently execute as the empty user.
	if job.UserID == "" {
		_ = s.jobRuns.Finish(ctx, runID, domain.JobRunStatusFailed, "job missing owner (user_id)")
		return
	}

	status := domain.JobRunStatusCompleted
	logLine := "ok"
	summary, err := runHandler(ctx, handler, job)
	switch {
	case errors.Is(err, ErrJobSkipped):
		// Deliberately did nothing, and the schedule stays on: the condition is
		// reversible and un-archiving must bring the job straight back.
		status = domain.JobRunStatusSkipped
		logLine = err.Error()
	case errors.Is(err, ErrJobTargetGone):
		status = domain.JobRunStatusFailed
		reason := targetGoneReason(err)
		logLine = reason + "；任务已自动停用"
		s.disableAfterTargetGone(ctx, job, reason)
	case err != nil:
		status = domain.JobRunStatusFailed
		logLine = err.Error()
	case strings.TrimSpace(summary) != "":
		logLine = summary
	}
	_ = s.jobRuns.Finish(ctx, runID, status, logLine)

	lastRun := time.Now().Unix()
	nextRun := lastRun
	if next, err := s.cron.NextRun(job.CronExpr); err == nil {
		nextRun = next.Unix()
	}
	_ = s.schedules.MarkRan(ctx, jobID, lastRun, nextRun)
}

// runHandler calls a job handler with a recover. Cron runs jobs on its own
// goroutine with an empty wrapper chain, so an unrecovered panic in a handler
// would take the whole backend down instead of failing one job run.
func runHandler(ctx context.Context, handler JobHandler, job domain.ScheduledJob) (summary string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("scheduled job %s (%s) panicked: %v\n%s", job.ID, job.Kind, rec, debug.Stack())
			err = fmt.Errorf("任务执行异常：%v", rec)
		}
	}()
	return handler(ctx, job)
}

// disableAfterTargetGone stops a job that can never succeed again, so it stops
// filling the run history with the same failure.
// targetGoneReason strips the sentinel's own text, leaving the more specific
// part the handler wrote (which names what is gone).
func targetGoneReason(err error) string {
	reason := strings.TrimSpace(err.Error())
	reason = strings.TrimPrefix(reason, ErrJobTargetGone.Error())
	reason = strings.TrimSpace(strings.TrimLeft(reason, "：: "))
	if reason == "" {
		return "任务的目标已不存在"
	}
	return reason
}

func (s *ScheduleService) disableAfterTargetGone(ctx context.Context, job domain.ScheduledJob, reason string) {
	job.Enabled = false
	if err := s.schedules.Update(ctx, job.UserID, job); err != nil {
		log.Printf("schedule %s: target gone but could not disable: %v", job.ID, err)
		return
	}
	s.cron.Unschedule(job.ID)
	if s.notifications == nil {
		return
	}
	_, _ = s.notifications.Dispatch(ctx, job.UserID, domain.Notification{
		Kind:     domain.NotificationKindSystem,
		Severity: domain.SeverityWarning,
		Title:    fmt.Sprintf("定时任务「%s」已停用", job.Name),
		BodyMD:   fmt.Sprintf("%s。修好目标后可以在调度页重新启用。", reason),
	}, []string{"inapp"})
}
