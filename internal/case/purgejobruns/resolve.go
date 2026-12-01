package purgejobruns

import (
	"context"
	"fmt"
	"time"

	"starterkit/internal/dbtime"
)

//go:generate go tool github.com/matryer/moq -out mocks_test.go -pkg purgejobruns_test . Env

type Env interface {
	DBDeleteJobRunsBefore(ctx context.Context, before dbtime.Stamp) error
	JobRunsRetention() time.Duration
	Now() time.Time
}

func Resolve(ctx context.Context, env Env) error {
	retention := env.JobRunsRetention()
	if retention <= 0 {
		return nil
	}

	cutoff := dbtime.At(env.Now().Add(-retention))

	err := env.DBDeleteJobRunsBefore(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("failed to purge job runs finished before %s: %w", cutoff.Format(time.RFC3339), err)
	}

	return nil
}
