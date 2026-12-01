package graph_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"starterkit/internal/audit"
	"starterkit/internal/case/listjobruns"
	"starterkit/internal/cronjobs"
	"starterkit/internal/db"
	"starterkit/internal/dbtime"
	"starterkit/internal/graph/model"
	"starterkit/internal/jobs"
	appmodel "starterkit/internal/model"
)

func failedBackup() db.JobRun {
	started := time.Date(2026, time.December, 1, 3, 30, 0, 0, time.UTC)
	text := "failed to copy the database: disk full"

	return db.JobRun{
		ID:         7,
		Job:        "backup-database",
		Outcome:    jobs.OutcomeFailed,
		StartedAt:  dbtime.At(started),
		FinishedAt: dbtime.At(started.Add(2 * time.Second)),
		DurationMs: 1834,
		Error:      &text,
	}
}

func TestACronJobCarriesItsLastRunAndNullBeforeItRan(t *testing.T) {
	env := adminEnv()
	env.CronScheduleFunc = func() []cronjobs.Scheduled {
		return []cronjobs.Scheduled{{ID: "backup-database", Spec: "30 3 * * *"}, {ID: "purge-audit-log", Spec: "0 4 * * *"}}
	}
	env.DBGetLastJobRunFunc = func(_ context.Context, job string) (db.JobRun, error) {
		if job == "backup-database" {
			return failedBackup(), nil
		}

		return db.JobRun{}, sql.ErrNoRows
	}

	out := query(t, env, `{ admin { cronJobs { id lastRun { outcome finishedAt { unix } duration { milliseconds formatted } error } } } }`)
	require.Empty(t, out.Errors)
	require.JSONEq(t, `{"admin":{"cronJobs":[
		{"id":"backup-database","lastRun":{"outcome":"FAILED","finishedAt":{"unix":1796095802},"duration":{"milliseconds":1834,"formatted":"1.834s"},"error":"failed to copy the database: disk full"}},
		{"id":"purge-audit-log","lastRun":null}
	]}}`, string(out.Data))
}

func TestRecentJobRunsListNewestFirstWithTheirTotal(t *testing.T) {
	env := adminEnv()
	env.ListJobRunsFunc = func(_ context.Context, first *int64) (*listjobruns.Result, error) {
		require.Equal(t, int64(1), *first)

		return &model.JobRuns{TotalCount: 2, Nodes: []db.JobRun{failedBackup()}}, nil
	}

	out := query(t, env, `{ admin { jobRuns(first: 1) { totalCount nodes { id job outcome startedAt { unix } } } } }`)
	require.Empty(t, out.Errors)
	require.JSONEq(t, `{"admin":{"jobRuns":{"totalCount":2,"nodes":[
		{"id":7,"job":"backup-database","outcome":"FAILED","startedAt":{"unix":1796095800}}
	]}}}`, string(out.Data))
}

func TestJobRunsAreRefusedToSomeoneWhoIsNotAnAdmin(t *testing.T) {
	env := adminEnv()
	env.CurrentAdminFunc = func(context.Context) (int64, error) {
		return 0, appmodel.ErrNotAdmin
	}
	env.WriteAuditFunc = func(context.Context, audit.Entry) {}
	env.MetricsIncreaseAdminDeniedFunc = func(context.Context, string) {}

	out := query(t, env, `{ admin { jobRuns { totalCount } cronJobs { lastRun { outcome } } } }`)
	require.NotEmpty(t, out.Errors)
	require.Empty(t, env.ListJobRunsCalls())
	require.Empty(t, env.DBGetLastJobRunCalls())
	require.Empty(t, env.CronScheduleCalls())
}
