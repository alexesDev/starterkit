package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"maragu.dev/goqite"
	goqitejobs "maragu.dev/goqite/jobs"

	"starterkit/internal/appconfig"
	"starterkit/internal/audit"
	"starterkit/internal/case/purgejobruns"
	"starterkit/internal/db"
	"starterkit/internal/graph/model"
	"starterkit/internal/jobs"
	"starterkit/internal/logger"
	"starterkit/internal/page"
)

func enqueueNamed(t *testing.T, a *app, name string) {
	t.Helper()

	_, err := goqitejobs.Create(t.Context(), a.queue, name, goqite.Message{Body: []byte("{}")})
	require.NoError(t, err)
}

func TestAJobNobodyRegisteredIsSetAsideBeforeTheRunnerStarts(t *testing.T) {
	a := newTestApp(t)
	a.RegisterJob(jobPurgeAuditLog, func(context.Context, []byte) error {
		return nil
	})

	enqueueNamed(t, a, "a-job-a-deploy-renamed")

	require.NoError(t, a.setAsideUnregisteredJobs(t.Context()))

	dead, err := a.DeadJobs(t.Context())
	require.NoError(t, err)
	require.Equal(t, int64(1), dead.SetAside)

	stop := a.startJobRunner()
	time.Sleep(50 * time.Millisecond)
	stop()

	msg, err := a.queue.Receive(t.Context())
	require.NoError(t, err)
	require.Nil(t, msg, "the set-aside job is still in the queue the runner reads")
}

func TestARegisteredJobStaysQueued(t *testing.T) {
	a := newTestApp(t)
	a.RegisterJob(jobPurgeAuditLog, func(context.Context, []byte) error {
		return nil
	})

	enqueueNamed(t, a, jobPurgeAuditLog)

	require.NoError(t, a.setAsideUnregisteredJobs(t.Context()))

	dead, err := a.DeadJobs(t.Context())
	require.NoError(t, err)
	require.Zero(t, dead.SetAside)
}

func TestStoppingTheRunnerWaitsForTheJobInFlight(t *testing.T) {
	a := newTestApp(t)

	started := make(chan struct{})
	finished := make(chan struct{})

	a.RegisterJob(jobPurgeAuditLog, func(ctx context.Context, _ []byte) error {
		close(started)
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		close(finished)

		return ctx.Err()
	})

	enqueueNamed(t, a, jobPurgeAuditLog)

	stop := a.startJobRunner()
	<-started
	stop()

	select {
	case <-finished:
	default:
		require.Fail(t, "the runner stopped before its job returned")
	}
}

func TestAnAuditFromAJobTransactionDoesNotWaitOnTheWriter(t *testing.T) {
	for _, failing := range []bool{false, true} {
		a := newTestApp(t)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)

		err := a.WithTransaction(ctx, func(txCtx context.Context, env *app) error {
			env.WriteAudit(txCtx, audit.Entry{Action: "job_did_something"})

			if failing {
				return errTestRollback
			}

			return nil
		})

		cancel()

		if failing {
			require.ErrorIs(t, err, errTestRollback)
		} else {
			require.NoError(t, err)
		}

		count, err := a.Queries.DBCountAuditLog(t.Context())
		require.NoError(t, err)
		require.Equal(t, int64(1), count, "the audit entry is lost when the job fails: %v", failing)
	}
}

type recordingLogger struct {
	logger.Logger

	warned []string
}

func (l *recordingLogger) Warn(msg string, _ ...any) {
	l.warned = append(l.warned, msg)
}

func (l *recordingLogger) Debug(string, ...any) {}

func TestAFailedJobIsLoggedAsAWarning(t *testing.T) {
	log := &recordingLogger{}
	jobs := jobLog{log: log}

	jobs.Info("Running job", "name", jobPurgeAuditLog)
	jobs.Info("Error running job", "name", jobPurgeAuditLog, "error", errors.New("disk full"))

	require.Equal(t, []string{"Error running job"}, log.warned)
}

func TestTheQueueListShowsAWaitingAndAReceivedJobByName(t *testing.T) {
	a := newTestApp(t)
	a.config = &appconfig.Config{Page: page.DefaultLimits()}

	enqueueNamed(t, a, jobPurgeAuditLog)

	received, err := a.queue.Receive(t.Context())
	require.NoError(t, err)
	require.NotNil(t, received)

	enqueueNamed(t, a, jobBackupDatabase)

	listed, err := a.ListJobQueue(t.Context(), nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), listed.TotalCount)

	states := map[string]model.QueuedJobState{}
	for _, node := range listed.Nodes {
		states[*node.Name] = node.State
	}

	require.Equal(t, model.QueuedJobStateReceived, states[jobPurgeAuditLog])
	require.Equal(t, model.QueuedJobStateWaiting, states[jobBackupDatabase])
}

func recordRun(t *testing.T, a *app, job string, finished time.Time) {
	t.Helper()

	run := jobs.Run{
		Job:        job,
		Outcome:    jobs.OutcomeSucceeded,
		StartedAt:  finished.Add(-time.Second),
		FinishedAt: finished,
	}

	require.NoError(t, a.RecordJobRun(t.Context(), run))
}

func TestAJobTheRunnerRanLeavesItsRunBehindAfterTheQueueDeletesIt(t *testing.T) {
	a := newTestApp(t)

	jobs.Register(a, jobPurgeAuditLog, func(context.Context, struct{}) error {
		return errors.New("disk full")
	})

	enqueueNamed(t, a, jobPurgeAuditLog)

	stop := a.startJobRunner()

	require.Eventually(t, func() bool {
		count, err := a.Queries.DBCountJobRuns(t.Context())
		return err == nil && count > 0
	}, 2*time.Second, 10*time.Millisecond)

	stop()

	last, err := a.Queries.DBGetLastJobRun(t.Context(), jobPurgeAuditLog)
	require.NoError(t, err)
	require.Equal(t, jobs.OutcomeFailed, last.Outcome)
	require.Equal(t, "failed to run purge-audit-log: disk full", *last.Error)
}

func TestTheLastRunOfAJobIsItsNewestRow(t *testing.T) {
	a := newTestApp(t)
	now := time.Date(2026, time.December, 1, 4, 0, 0, 0, time.UTC)

	recordRun(t, a, jobBackupDatabase, now.Add(-2*time.Hour))
	recordRun(t, a, jobBackupDatabase, now.Add(-time.Hour))
	recordRun(t, a, jobPurgeAuditLog, now)

	last, err := a.Queries.DBGetLastJobRun(t.Context(), jobBackupDatabase)
	require.NoError(t, err)
	require.True(t, now.Add(-time.Hour).Equal(last.FinishedAt.Time))

	_, err = a.Queries.DBGetLastJobRun(t.Context(), "a-job-that-never-ran")
	require.True(t, db.IsNotFound(err))
}

func TestPurgingJobRunsKeepsOnlyTheRetention(t *testing.T) {
	a := newTestApp(t)
	a.config = &appconfig.Config{Jobs: jobs.Config{RunsRetention: 24 * time.Hour}}
	now := a.Now()

	recordRun(t, a, jobBackupDatabase, now.Add(-25*time.Hour))
	recordRun(t, a, jobBackupDatabase, now.Add(-23*time.Hour))
	recordRun(t, a, jobPurgeAuditLog, now)

	err := a.WithTransaction(t.Context(), func(txCtx context.Context, env *app) error {
		return purgejobruns.Resolve(txCtx, env)
	})
	require.NoError(t, err)

	a.config = &appconfig.Config{Page: page.DefaultLimits()}

	listed, err := a.ListJobRuns(t.Context(), nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), listed.TotalCount)

	for _, run := range listed.Nodes {
		require.True(t, run.FinishedAt.After(now.Add(-24*time.Hour)), "a run older than the retention survived")
	}
}
