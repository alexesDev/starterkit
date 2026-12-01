// Package cronjobs wraps robfig/cron with overlap suppression and panic
// recovery. See docs/jobs-and-cron.md.
package cronjobs

import (
	"context"
	"fmt"
	"sync"

	"github.com/robfig/cron/v3"

	"starterkit/internal/dbtime"
	"starterkit/internal/logger"
)

type Env interface {
	Logger() logger.Logger
	MetricsRecordCronRun(ctx context.Context, job string, err error)
}

type Job struct {
	ID   string
	Spec string
	Run  func(ctx context.Context) error
}

type Scheduled struct {
	ID        string
	Spec      string
	NextRunAt *dbtime.Stamp
}

type added struct {
	job   Job
	entry cron.EntryID
}

type Runner struct {
	cron    *cron.Cron
	env     Env
	ctx     context.Context
	mu      sync.Mutex
	running map[string]bool
	added   []added
}

func New(ctx context.Context, env Env) *Runner {
	return &Runner{
		cron:    cron.New(),
		env:     env,
		ctx:     ctx,
		running: map[string]bool{},
	}
}

func (r *Runner) Add(job Job) error {
	entry, err := r.cron.AddFunc(job.Spec, func() { r.run(job) })
	if err != nil {
		return fmt.Errorf("failed to schedule cron job %s: %w", job.ID, err)
	}

	r.mu.Lock()
	r.added = append(r.added, added{job: job, entry: entry})
	r.mu.Unlock()

	return nil
}

func (r *Runner) Schedule() []Scheduled {
	r.mu.Lock()
	jobs := r.added
	r.mu.Unlock()

	scheduled := make([]Scheduled, 0, len(jobs))

	for _, job := range jobs {
		entry := Scheduled{ID: job.job.ID, Spec: job.job.Spec}

		next := r.cron.Entry(job.entry).Next
		if !next.IsZero() {
			stamp := dbtime.At(next)
			entry.NextRunAt = &stamp
		}

		scheduled = append(scheduled, entry)
	}

	return scheduled
}

func (r *Runner) run(job Job) {
	r.mu.Lock()

	if r.running[job.ID] {
		r.mu.Unlock()
		r.env.Logger().Warn("cron job still running, skipping tick", "job", job.ID)

		return
	}

	r.running[job.ID] = true
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		delete(r.running, job.ID)
		r.mu.Unlock()
	}()

	err := r.call(job)
	r.env.MetricsRecordCronRun(r.ctx, job.ID, err)

	if err != nil {
		r.env.Logger().Error("cron job failed", "job", job.ID, "error", err)
	}
}

func (r *Runner) call(job Job) (err error) {
	defer func() {
		recovered := recover()
		if recovered != nil {
			err = fmt.Errorf("cron job panicked: %v", recovered)
		}
	}()

	return job.Run(r.ctx)
}

func (r *Runner) Start() {
	r.cron.Start()
}

func (r *Runner) Stop() {
	<-r.cron.Stop().Done()
}
