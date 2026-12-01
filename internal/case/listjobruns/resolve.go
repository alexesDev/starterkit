package listjobruns

import (
	"context"
	"fmt"

	"starterkit/internal/db"
	"starterkit/internal/graph/model"
	"starterkit/internal/page"
)

//go:generate go tool github.com/matryer/moq -out mocks_test.go -pkg listjobruns_test . Env

type Env interface {
	PageLimits() page.Limits
	DBListJobRuns(ctx context.Context, limit int64) ([]db.JobRun, error)
	DBCountJobRuns(ctx context.Context) (int64, error)
}

type Input struct {
	First *int64
}

type Result = model.JobRuns

func Resolve(ctx context.Context, env Env, input Input) (*Result, error) {
	window := env.PageLimits().Window(page.Args{First: input.First})

	runs, err := env.DBListJobRuns(ctx, window.Limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list job runs: %w", err)
	}

	total, err := env.DBCountJobRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to count job runs: %w", err)
	}

	return &Result{TotalCount: total, Nodes: runs}, nil
}
