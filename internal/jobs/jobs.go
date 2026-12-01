// Package jobs is the typed seam over the SQLite-backed queue.
//
// Register captures the case's Env in a closure, so the compiler proves the
// wiring at the registration site. The generic parameter only unmarshals the
// payload; it is not standing in for a runtime type assertion. See
// docs/jobs-and-cron.md.
package jobs

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"time"

	"starterkit/internal/logger"
)

//go:generate go tool github.com/matryer/moq -out mocks_test.go -pkg jobs_test . Env

type Env interface {
	RegisterJob(id string, handler func(ctx context.Context, body []byte) error)
	Now() time.Time
	Logger() logger.Logger
	RecordJobRun(ctx context.Context, run Run) error
	MetricsIncreaseJobFinished(ctx context.Context, job string, err error)
	MetricsIncreaseJobRunUnrecorded(ctx context.Context, job string)
}

func Register[P any](env Env, jobID string, handler func(context.Context, P) error) {
	env.RegisterJob(jobID, func(ctx context.Context, body []byte) error {
		attempt := Run{Job: jobID, StartedAt: env.Now()}

		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			panicErr := fmt.Errorf("%s panicked: %v", jobID, recovered)
			finish(ctx, env, attempt.ended(OutcomePanicked), panicErr)

			panic(recovered)
		}()

		err := run(ctx, jobID, body, handler)
		if err != nil {
			finish(ctx, env, attempt.ended(OutcomeFailed), err)

			return err
		}

		finish(ctx, env, attempt.ended(OutcomeSucceeded), nil)

		return nil
	})
}

func run[P any](ctx context.Context, jobID string, body []byte, handler func(context.Context, P) error) error {
	var params P

	err := json.Unmarshal(body, &params)
	if err != nil {
		return fmt.Errorf("failed to unmarshal %s params: %w", jobID, err)
	}

	err = handler(ctx, params)
	if err != nil {
		return fmt.Errorf("failed to run %s: %w", jobID, err)
	}

	return nil
}

func finish(ctx context.Context, env Env, jobRun Run, err error) {
	env.MetricsIncreaseJobFinished(ctx, jobRun.Job, err)

	jobRun.FinishedAt = env.Now()

	if err != nil {
		text := errorText(err)
		jobRun.Error = &text
	}

	recordErr := env.RecordJobRun(context.WithoutCancel(ctx), jobRun)
	if recordErr != nil {
		env.Logger().Error("failed to record a job run", "job", jobRun.Job, "outcome", string(jobRun.Outcome), "error", recordErr)
		env.MetricsIncreaseJobRunUnrecorded(ctx, jobRun.Job)
	}
}

type envelope struct {
	Name    string
	Message []byte
}

func Name(body []byte) (string, error) {
	var decoded envelope

	err := gob.NewDecoder(bytes.NewReader(body)).Decode(&decoded)
	if err != nil {
		return "", fmt.Errorf("failed to decode a queued job: %w", err)
	}

	return decoded.Name, nil
}
