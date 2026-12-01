package listjobqueue

import (
	"context"
	"fmt"
	"time"

	"starterkit/internal/db"
	"starterkit/internal/dbtime"
	"starterkit/internal/graph/model"
	"starterkit/internal/jobs"
	"starterkit/internal/page"
)

//go:generate go tool github.com/matryer/moq -out mocks_test.go -pkg listjobqueue_test . Env

type Env interface {
	PageLimits() page.Limits
	DBListJobMessages(ctx context.Context, limit int64) ([]db.DBListJobMessagesRow, error)
	DBCountJobMessages(ctx context.Context) (int64, error)
	Now() time.Time
}

type Input struct {
	First      *int64
	DeadQueue  string
	MaxReceive int64
}

type Result = model.JobQueue

func Resolve(ctx context.Context, env Env, input Input) (*Result, error) {
	window := env.PageLimits().Window(page.Args{First: input.First})

	rows, err := env.DBListJobMessages(ctx, window.Limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list queued jobs: %w", err)
	}

	total, err := env.DBCountJobMessages(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to count queued jobs: %w", err)
	}

	now := env.Now()
	nodes := make([]model.QueuedJob, 0, len(rows))

	for _, row := range rows {
		node, convertErr := queuedJob(row, input, now)
		if convertErr != nil {
			return nil, convertErr
		}

		nodes = append(nodes, node)
	}

	return &Result{TotalCount: total, Nodes: nodes}, nil
}

func queuedJob(row db.DBListJobMessagesRow, input Input, now time.Time) (model.QueuedJob, error) {
	enqueued, err := stamp(row.Created)
	if err != nil {
		return model.QueuedJob{}, fmt.Errorf("job %s: %w", row.ID, err)
	}

	updated, err := stamp(row.Updated)
	if err != nil {
		return model.QueuedJob{}, fmt.Errorf("job %s: %w", row.ID, err)
	}

	visible, err := stamp(row.Timeout)
	if err != nil {
		return model.QueuedJob{}, fmt.Errorf("job %s: %w", row.ID, err)
	}

	node := model.QueuedJob{
		ID:          row.ID,
		State:       state(row, input, visible.After(now)),
		Attempts:    row.Received,
		MaxAttempts: input.MaxReceive,
		EnqueuedAt:  &enqueued,
		UpdatedAt:   &updated,
	}

	name, err := jobs.Name(row.Body)
	if err == nil {
		node.Name = &name
	}

	return node, nil
}

func state(row db.DBListJobMessagesRow, input Input, hidden bool) model.QueuedJobState {
	switch {
	case row.Queue == input.DeadQueue:
		return model.QueuedJobStateSetAside
	case row.Received == 0:
		return model.QueuedJobStateWaiting
	case hidden:
		return model.QueuedJobStateReceived
	case row.Received >= input.MaxReceive:
		return model.QueuedJobStateExhausted
	default:
		return model.QueuedJobStateRetryDue
	}
}

func stamp(raw string) (dbtime.Stamp, error) {
	moment, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return dbtime.Stamp{}, fmt.Errorf("failed to read queue time %q: %w", raw, err)
	}

	return dbtime.At(moment), nil
}
