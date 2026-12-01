package cronjobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"starterkit/internal/logger"
)

type recordedRun struct {
	job string
	err error
}

type recordingEnv struct {
	runs []recordedRun
}

func (e *recordingEnv) Logger() logger.Logger {
	return logger.Discard()
}

func (e *recordingEnv) MetricsRecordCronRun(_ context.Context, job string, err error) {
	e.runs = append(e.runs, recordedRun{job: job, err: err})
}

func TestARunReportsItsOutcomeAndAPanicIsAFailure(t *testing.T) {
	env := &recordingEnv{}
	runner := New(t.Context(), env)

	runner.run(Job{ID: "ok", Run: func(context.Context) error {
		return nil
	}})
	runner.run(Job{ID: "failed", Run: func(context.Context) error {
		return errors.New("queue is locked")
	}})
	runner.run(Job{ID: "panicked", Run: func(context.Context) error {
		panic("nil map")
	}})

	require.Len(t, env.runs, 3)
	require.NoError(t, env.runs[0].err)
	require.EqualError(t, env.runs[1].err, "queue is locked")
	require.ErrorContains(t, env.runs[2].err, "nil map")
}

func TestTheScheduleListsEveryJobWithItsNextRunOnceStarted(t *testing.T) {
	runner := New(t.Context(), &recordingEnv{})
	require.NoError(t, runner.Add(Job{ID: "purge-audit-log", Spec: "0 4 * * *"}))

	before := runner.Schedule()
	require.Len(t, before, 1)
	require.Equal(t, "purge-audit-log", before[0].ID)
	require.Equal(t, "0 4 * * *", before[0].Spec)
	require.Nil(t, before[0].NextRunAt, "robfig computes the next run when the scheduler starts")

	runner.Start()
	defer runner.Stop()

	after := runner.Schedule()
	require.NotNil(t, after[0].NextRunAt)
	require.Equal(t, 4, after[0].NextRunAt.In(time.Local).Hour())
	require.True(t, after[0].NextRunAt.After(time.Now()))
}
