package jobs_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"starterkit/internal/jobs"
	"starterkit/internal/logger"
)

type params struct {
	Name string `json:"name"`
}

func registered(t *testing.T, handler func(context.Context, params) error) (*EnvMock, func(context.Context, []byte) error) {
	t.Helper()

	var registeredHandler func(context.Context, []byte) error

	clock := time.Date(2026, time.December, 1, 3, 30, 0, 0, time.UTC)

	env := &EnvMock{
		RegisterJobFunc: func(_ string, handler func(context.Context, []byte) error) {
			registeredHandler = handler
		},
		NowFunc: func() time.Time {
			clock = clock.Add(1500 * time.Millisecond)

			return clock
		},
		LoggerFunc:                          logger.Discard,
		RecordJobRunFunc:                    func(context.Context, jobs.Run) error { return nil },
		MetricsIncreaseJobFinishedFunc:      func(context.Context, string, error) {},
		MetricsIncreaseJobRunUnrecordedFunc: func(context.Context, string) {},
	}

	jobs.Register(env, "send-report", handler)
	require.NotNil(t, registeredHandler)

	return env, registeredHandler
}

func onlyRun(t *testing.T, env *EnvMock) jobs.Run {
	t.Helper()

	calls := env.RecordJobRunCalls()
	require.Len(t, calls, 1)

	return calls[0].Run
}

func TestASucceededRunIsRecordedWithItsDurationAndNoError(t *testing.T) {
	var got params

	env, handler := registered(t, func(_ context.Context, p params) error {
		got = p
		return nil
	})

	require.NoError(t, handler(t.Context(), []byte(`{"name":"weekly"}`)))
	require.Equal(t, "weekly", got.Name)

	run := onlyRun(t, env)
	require.Equal(t, "send-report", run.Job)
	require.Equal(t, jobs.OutcomeSucceeded, run.Outcome)
	require.Equal(t, jobs.Duration(1500), run.Duration())
	require.Nil(t, run.Error)
}

func TestAFailedRunIsRecordedWithItsErrorAndTheJobStillFails(t *testing.T) {
	env, handler := registered(t, func(context.Context, params) error {
		return errors.New("smtp refused")
	})

	err := handler(t.Context(), []byte(`{}`))
	require.ErrorContains(t, err, "smtp refused")

	run := onlyRun(t, env)
	require.Equal(t, jobs.OutcomeFailed, run.Outcome)
	require.NotNil(t, run.Error)
	require.Equal(t, "failed to run send-report: smtp refused", *run.Error)
	require.Error(t, env.MetricsIncreaseJobFinishedCalls()[0].Err)
}

func TestAPayloadThatDoesNotDecodeIsAFailedRun(t *testing.T) {
	env, handler := registered(t, func(context.Context, params) error {
		require.Fail(t, "the handler ran on a payload that did not decode")
		return nil
	})

	require.Error(t, handler(t.Context(), []byte(`not json`)))
	require.Equal(t, jobs.OutcomeFailed, onlyRun(t, env).Outcome)
}

func TestAPanickedRunIsRecordedAndThePanicCarriesOn(t *testing.T) {
	env, handler := registered(t, func(context.Context, params) error {
		panic("nil map")
	})

	require.PanicsWithValue(t, "nil map", func() {
		_ = handler(t.Context(), []byte(`{}`))
	})

	run := onlyRun(t, env)
	require.Equal(t, jobs.OutcomePanicked, run.Outcome)
	require.Equal(t, "send-report panicked: nil map", *run.Error)
	require.Error(t, env.MetricsIncreaseJobFinishedCalls()[0].Err, "a panic is counted as a finished job with an error")
}

func TestALongErrorIsCutOnACharacterBoundary(t *testing.T) {
	env, handler := registered(t, func(context.Context, params) error {
		return errors.New(strings.Repeat("é", 2000))
	})

	require.Error(t, handler(t.Context(), []byte(`{}`)))

	text := *onlyRun(t, env).Error
	require.LessOrEqual(t, len(text), 1000)
	require.True(t, strings.HasPrefix(text, "failed to run send-report: éé"))
	require.Equal(t, strings.ToValidUTF8(text, ""), text, "the cut split a character")
}

func TestARunThatCannotBeRecordedDoesNotChangeTheJobsResult(t *testing.T) {
	env, handler := registered(t, func(context.Context, params) error {
		return nil
	})
	env.RecordJobRunFunc = func(context.Context, jobs.Run) error {
		return errors.New("database is locked")
	}

	require.NoError(t, handler(t.Context(), []byte(`{}`)))

	unrecorded := env.MetricsIncreaseJobRunUnrecordedCalls()
	require.Len(t, unrecorded, 1)
	require.Equal(t, "send-report", unrecorded[0].Job)
}

func TestARunIsRecordedEvenWhenTheJobsContextWasCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())

	env, handler := registered(t, func(context.Context, params) error {
		cancel()
		return context.Canceled
	})

	var recordCtxErr error

	env.RecordJobRunFunc = func(recordCtx context.Context, _ jobs.Run) error {
		recordCtxErr = recordCtx.Err()
		return nil
	}

	require.Error(t, handler(ctx, []byte(`{}`)))
	require.NoError(t, recordCtxErr, "the record was written on the cancelled job context")
}
