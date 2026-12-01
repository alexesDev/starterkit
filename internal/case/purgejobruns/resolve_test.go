package purgejobruns_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"starterkit/internal/case/purgejobruns"
	"starterkit/internal/dbtime"
)

func now() time.Time {
	return time.Date(2026, time.August, 10, 4, 0, 0, 0, time.UTC)
}

func TestResolveDeletesEverythingOlderThanTheRetention(t *testing.T) {
	var cutoff dbtime.Stamp

	env := &EnvMock{
		JobRunsRetentionFunc: func() time.Duration { return 14 * 24 * time.Hour },
		NowFunc:              now,
		DBDeleteJobRunsBeforeFunc: func(_ context.Context, before dbtime.Stamp) error {
			cutoff = before
			return nil
		},
	}

	require.NoError(t, purgejobruns.Resolve(t.Context(), env))
	require.True(t, now().Add(-14*24*time.Hour).Equal(cutoff.Time))
}

func TestResolveDoesNothingWhenRetentionIsDisabled(t *testing.T) {
	env := &EnvMock{
		JobRunsRetentionFunc: func() time.Duration { return 0 },
		NowFunc:              now,
	}

	require.NoError(t, purgejobruns.Resolve(t.Context(), env))
	require.Empty(t, env.DBDeleteJobRunsBeforeCalls(), "retention 0 must not delete anything")
}

func TestResolveDoesNothingWhenRetentionIsNegative(t *testing.T) {
	env := &EnvMock{
		JobRunsRetentionFunc: func() time.Duration { return -time.Hour },
		NowFunc:              now,
	}

	require.NoError(t, purgejobruns.Resolve(t.Context(), env))
	require.Empty(t, env.DBDeleteJobRunsBeforeCalls())
}
