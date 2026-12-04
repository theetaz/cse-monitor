// Package jobs is a small in-process scheduler for named background jobs.
//
// Each job has a Schedule (cron in Asia/Colombo time, or a fixed interval), runs
// at most once at a time (in-process flag plus an optional cross-process Locker,
// e.g. a PostgreSQL advisory lock), and has its last-run status persisted through
// a StatusStore so GET /api/v1/jobs can report it.
//
// Registering a job is one line:
//
//	sched.Add("filings", jobs.MustCron("0 17 * * 1-5"), filingsJob, jobs.TradingDaysOnly(), jobs.Timeout(2*time.Hour))
//
// where filingsJob has the signature func(ctx context.Context) error.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Func is the body of a job. Return Skipped(reason) when there was nothing to do.
type Func func(ctx context.Context) error

// Status values recorded for a run.
const (
	StatusRunning = "running"
	StatusOK      = "ok"
	StatusError   = "error"
	StatusSkipped = "skipped"
)

type skippedError struct{ reason string }

func (e skippedError) Error() string { return "skipped: " + e.reason }

// Skipped marks a run as intentionally skipped (recorded as "skipped", not "error").
func Skipped(reason string) error { return skippedError{reason: reason} }

// ErrAlreadyRunning is returned by RunNow when the job is in progress.
var ErrAlreadyRunning = errors.New("job already running")

// Record is the persisted last-run status of a job.
type Record struct {
	Name           string     `json:"name"`
	LastStartedAt  *time.Time `json:"lastStartedAt,omitempty"`
	LastFinishedAt *time.Time `json:"lastFinishedAt,omitempty"`
	LastSuccessAt  *time.Time `json:"lastSuccessAt,omitempty"`
	LastStatus     string     `json:"lastStatus,omitempty"`
	LastError      string     `json:"lastError,omitempty"`
	LastDurationMs int64      `json:"lastDurationMs"`
	RunCount       int64      `json:"runCount"`
	FailCount      int64      `json:"failCount"`
}

// Run describes one finished execution.
type Run struct {
	Name       string
	Trigger    string // "schedule" | "startup" | "manual"
	StartedAt  time.Time
	FinishedAt time.Time
	Status     string
	Error      string
}

// StatusStore persists job status. Implemented by db.Repo; MemoryStore otherwise.
type StatusStore interface {
	LoadJobRecords(ctx context.Context) (map[string]Record, error)
	MarkJobStarted(ctx context.Context, name string, startedAt time.Time) error
	SaveJobRun(ctx context.Context, rec Record, run Run) error
}

// Locker provides a cross-process lock per job name (optional).
type Locker interface {
	TryJobLock(ctx context.Context, name string) (release func(), ok bool, err error)
}

// Job is a registered job definition.
type Job struct {
	Name            string
	Description     string
	Schedule        Schedule
	Run             Func
	Timeout         time.Duration
	TradingDaysOnly bool
	RunOnStart      bool
}

// Option customises a job at registration.
type Option func(*Job)

// Timeout bounds a single run (default 1 hour).
func Timeout(d time.Duration) Option { return func(j *Job) { j.Timeout = d } }

// TradingDaysOnly skips scheduled slots that fall on CSE non-trading days.
func TradingDaysOnly() Option { return func(j *Job) { j.TradingDaysOnly = true } }

// RunOnStart also runs the job once shortly after the scheduler starts.
func RunOnStart() Option { return func(j *Job) { j.RunOnStart = true } }

// Description sets a human-readable description shown by the status endpoint.
func Description(s string) Option { return func(j *Job) { j.Description = s } }

// JobStatus is the read-only view served by GET /api/v1/jobs.
type JobStatus struct {
	Record
	Description     string     `json:"description,omitempty"`
	Schedule        string     `json:"schedule"`
	TradingDaysOnly bool       `json:"tradingDaysOnly"`
	Running         bool       `json:"running"`
	NextRunAt       *time.Time `json:"nextRunAt,omitempty"`
}

type jobState struct {
	job     Job
	mu      sync.Mutex
	running bool
	next    time.Time
	rec     Record
}

// Scheduler runs registered jobs.
type Scheduler struct {
	cal    *marketcal.Calendar
	store  StatusStore
	locker Locker
	now    func() time.Time
	// startDelay postpones RunOnStart jobs so the server can finish warming up.
	startDelay time.Duration

	mu      sync.RWMutex
	jobs    map[string]*jobState
	order   []string
	started bool
	ctx     context.Context
	wg      sync.WaitGroup
}

// New creates a scheduler. store and locker may be nil (in-memory status, no
// cross-process lock); cal defaults to marketcal.Default().
func New(cal *marketcal.Calendar, store StatusStore, locker Locker) *Scheduler {
	if cal == nil {
		cal = marketcal.Default()
	}
	if store == nil {
		store = NewMemoryStore()
	}
	return &Scheduler{
		cal:        cal,
		store:      store,
		locker:     locker,
		now:        time.Now,
		startDelay: 3 * time.Second,
		jobs:       map[string]*jobState{},
	}
}

// Add registers a job in one line. See the package documentation.
func (s *Scheduler) Add(name string, schedule Schedule, fn Func, opts ...Option) error {
	j := Job{Name: name, Schedule: schedule, Run: fn}
	for _, o := range opts {
		o(&j)
	}
	return s.Register(j)
}

// MustAdd is Add that panics on error (duplicate or invalid registration).
func (s *Scheduler) MustAdd(name string, schedule Schedule, fn Func, opts ...Option) {
	if err := s.Add(name, schedule, fn, opts...); err != nil {
		panic(err)
	}
}

// Register adds a job definition. Jobs registered after Start begin immediately.
func (s *Scheduler) Register(j Job) error {
	if j.Name == "" || j.Run == nil || j.Schedule == nil {
		return fmt.Errorf("jobs: name, schedule and run function are required")
	}
	if j.Timeout <= 0 {
		j.Timeout = time.Hour
	}
	s.mu.Lock()
	if _, dup := s.jobs[j.Name]; dup {
		s.mu.Unlock()
		return fmt.Errorf("jobs: %q already registered", j.Name)
	}
	st := &jobState{job: j, rec: Record{Name: j.Name}}
	s.jobs[j.Name] = st
	s.order = append(s.order, j.Name)
	started, ctx := s.started, s.ctx
	s.mu.Unlock()
	if started {
		s.launch(ctx, st)
	}
	return nil
}

// Start loads persisted status and starts one timer loop per job. It returns
// immediately; loops stop when ctx is cancelled.
func (s *Scheduler) Start(ctx context.Context) {
	loadCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	recs, err := s.store.LoadJobRecords(loadCtx)
	cancel()
	if err != nil {
		log.Printf("jobs: load status: %v", err)
	}
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started, s.ctx = true, ctx
	states := make([]*jobState, 0, len(s.order))
	for _, name := range s.order {
		st := s.jobs[name]
		if r, ok := recs[name]; ok {
			st.mu.Lock()
			st.rec = r
			st.rec.Name = name
			st.mu.Unlock()
		}
		states = append(states, st)
	}
	s.mu.Unlock()
	for _, st := range states {
		s.launch(ctx, st)
	}
}

// Wait blocks until all job loops have exited (after ctx cancellation).
func (s *Scheduler) Wait() { s.wg.Wait() }

func (s *Scheduler) launch(ctx context.Context, st *jobState) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.loop(ctx, st)
	}()
}

func (s *Scheduler) loop(ctx context.Context, st *jobState) {
	if st.job.RunOnStart {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.startDelay):
		}
		s.execute(ctx, st, "startup")
	}
	for {
		next := s.nextRun(st.job, s.now())
		st.mu.Lock()
		st.next = next
		st.mu.Unlock()
		if next.IsZero() {
			log.Printf("jobs: %s has no future run time; loop stopped", st.job.Name)
			return
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		s.execute(ctx, st, "schedule")
	}
}

// nextRun returns the next slot after t, skipping non-trading days when required.
func (s *Scheduler) nextRun(j Job, t time.Time) time.Time {
	next := j.Schedule.Next(t)
	if !j.TradingDaysOnly {
		return next
	}
	for i := 0; i < 2000 && !next.IsZero() && !s.cal.IsTradingDay(next); i++ {
		next = j.Schedule.Next(next)
	}
	return next
}

// RunNow starts a job immediately in the background (e.g. from an admin action).
func (s *Scheduler) RunNow(name string) error {
	s.mu.RLock()
	st, ok := s.jobs[name]
	ctx := s.ctx
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("jobs: unknown job %q", name)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	st.mu.Lock()
	busy := st.running
	st.mu.Unlock()
	if busy {
		return ErrAlreadyRunning
	}
	go s.execute(ctx, st, "manual")
	return nil
}

// RunSync runs a job in the calling goroutine and returns its error (CLI use).
func (s *Scheduler) RunSync(ctx context.Context, name string) error {
	s.mu.RLock()
	st, ok := s.jobs[name]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("jobs: unknown job %q", name)
	}
	return s.execute(ctx, st, "manual")
}

func (s *Scheduler) execute(ctx context.Context, st *jobState, trigger string) (runErr error) {
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		log.Printf("jobs: %s still running; %s trigger skipped", st.job.Name, trigger)
		return ErrAlreadyRunning
	}
	st.running = true
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.running = false
		st.mu.Unlock()
	}()

	if s.locker != nil {
		lockCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		release, ok, err := s.locker.TryJobLock(lockCtx, st.job.Name)
		cancel()
		if err != nil {
			log.Printf("jobs: %s lock error: %v (running without cross-process lock)", st.job.Name, err)
		} else if !ok {
			log.Printf("jobs: %s is running in another process; skipped", st.job.Name)
			return ErrAlreadyRunning
		} else {
			defer release()
		}
	}

	started := s.now()
	st.mu.Lock()
	st.rec.LastStartedAt = &started
	st.rec.LastStatus = StatusRunning
	st.mu.Unlock()
	{
		pCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := s.store.MarkJobStarted(pCtx, st.job.Name, started); err != nil {
			log.Printf("jobs: %s persist start: %v", st.job.Name, err)
		}
		cancel()
	}

	runCtx, cancel := context.WithTimeout(ctx, st.job.Timeout)
	func() {
		defer func() {
			if r := recover(); r != nil {
				runErr = fmt.Errorf("panic: %v", r)
			}
		}()
		runErr = st.job.Run(runCtx)
	}()
	cancel()

	finished := s.now()
	status := StatusOK
	errText := ""
	var skip skippedError
	switch {
	case runErr == nil:
	case errors.As(runErr, &skip):
		status, errText = StatusSkipped, skip.reason
	default:
		status, errText = StatusError, runErr.Error()
	}

	st.mu.Lock()
	st.rec.LastFinishedAt = &finished
	st.rec.LastStatus = status
	st.rec.LastError = errText
	st.rec.LastDurationMs = finished.Sub(started).Milliseconds()
	st.rec.RunCount++
	if status == StatusError {
		st.rec.FailCount++
	} else {
		st.rec.LastSuccessAt = &finished
	}
	rec := st.rec
	st.mu.Unlock()

	pCtx, pCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := s.store.SaveJobRun(pCtx, rec, Run{
		Name: st.job.Name, Trigger: trigger, StartedAt: started, FinishedAt: finished, Status: status, Error: errText,
	}); err != nil {
		log.Printf("jobs: %s persist result: %v", st.job.Name, err)
	}
	pCancel()

	if status == StatusError {
		log.Printf("jobs: %s failed after %s: %s", st.job.Name, finished.Sub(started).Round(time.Millisecond), errText)
	} else {
		log.Printf("jobs: %s %s in %s", st.job.Name, status, finished.Sub(started).Round(time.Millisecond))
	}
	if status == StatusSkipped {
		return nil
	}
	return runErr
}

// Status returns the status of every registered job, sorted by name.
func (s *Scheduler) Status() []JobStatus {
	s.mu.RLock()
	states := make([]*jobState, 0, len(s.jobs))
	for _, st := range s.jobs {
		states = append(states, st)
	}
	s.mu.RUnlock()
	out := make([]JobStatus, 0, len(states))
	for _, st := range states {
		st.mu.Lock()
		js := JobStatus{
			Record:          st.rec,
			Description:     st.job.Description,
			Schedule:        st.job.Schedule.String(),
			TradingDaysOnly: st.job.TradingDaysOnly,
			Running:         st.running,
		}
		if !st.next.IsZero() {
			n := st.next
			js.NextRunAt = &n
		}
		st.mu.Unlock()
		out = append(out, js)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// MemoryStore keeps job status in memory (used without PostgreSQL).
type MemoryStore struct {
	mu   sync.Mutex
	recs map[string]Record
	runs []Run
}

// NewMemoryStore returns an empty in-memory StatusStore.
func NewMemoryStore() *MemoryStore { return &MemoryStore{recs: map[string]Record{}} }

// LoadJobRecords implements StatusStore.
func (m *MemoryStore) LoadJobRecords(context.Context) (map[string]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]Record, len(m.recs))
	for k, v := range m.recs {
		out[k] = v
	}
	return out, nil
}

// MarkJobStarted implements StatusStore.
func (m *MemoryStore) MarkJobStarted(_ context.Context, name string, startedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.recs[name]
	r.Name, r.LastStartedAt, r.LastStatus = name, &startedAt, StatusRunning
	m.recs[name] = r
	return nil
}

// SaveJobRun implements StatusStore.
func (m *MemoryStore) SaveJobRun(_ context.Context, rec Record, run Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recs[rec.Name] = rec
	m.runs = append(m.runs, run)
	if len(m.runs) > 500 {
		m.runs = m.runs[len(m.runs)-500:]
	}
	return nil
}

// Runs returns the recorded runs (for tests).
func (m *MemoryStore) Runs() []Run {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Run(nil), m.runs...)
}
