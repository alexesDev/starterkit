package listjobqueue_test

import (
	"bytes"
	"context"
	"encoding/gob"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"starterkit/internal/case/listjobqueue"
	"starterkit/internal/db"
	"starterkit/internal/graph/model"
	"starterkit/internal/page"
)

const (
	past   = "2026-12-01T11:59:00.000Z"
	future = "2026-12-01T12:04:00.000Z"
)

func body(t *testing.T, name string) []byte {
	t.Helper()

	var buf bytes.Buffer

	envelope := struct {
		Name    string
		Message []byte
	}{Name: name, Message: []byte("{}")}

	require.NoError(t, gob.NewEncoder(&buf).Encode(envelope))

	return buf.Bytes()
}

func message(t *testing.T, id, queue string, received int64, timeout string) db.DBListJobMessagesRow {
	t.Helper()

	return db.DBListJobMessagesRow{
		ID:       id,
		Queue:    queue,
		Body:     body(t, "purge-audit-log"),
		Created:  past,
		Updated:  past,
		Timeout:  timeout,
		Received: received,
	}
}

func env(rows []db.DBListJobMessagesRow, asked *int64) *EnvMock {
	return &EnvMock{
		PageLimitsFunc: func() page.Limits {
			return page.Limits{Default: 50, Max: 500}
		},
		DBListJobMessagesFunc: func(_ context.Context, limit int64) ([]db.DBListJobMessagesRow, error) {
			*asked = limit
			return rows, nil
		},
		DBCountJobMessagesFunc: func(context.Context) (int64, error) {
			return 120, nil
		},
		NowFunc: func() time.Time {
			return time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
		},
	}
}

func input() listjobqueue.Input {
	return listjobqueue.Input{DeadQueue: "jobs-dead", MaxReceive: 3}
}

func TestEachMessageGetsTheStateItsRowShows(t *testing.T) {
	rows := []db.DBListJobMessagesRow{
		message(t, "waiting", "jobs", 0, past),
		message(t, "received", "jobs", 1, future),
		message(t, "retry", "jobs", 2, past),
		message(t, "exhausted", "jobs", 3, past),
		message(t, "aside", "jobs-dead", 0, past),
	}

	var asked int64

	result, err := listjobqueue.Resolve(t.Context(), env(rows, &asked), input())
	require.NoError(t, err)

	states := make([]model.QueuedJobState, 0, len(result.Nodes))
	for _, node := range result.Nodes {
		states = append(states, node.State)
	}

	expected := []model.QueuedJobState{
		model.QueuedJobStateWaiting,
		model.QueuedJobStateReceived,
		model.QueuedJobStateRetryDue,
		model.QueuedJobStateExhausted,
		model.QueuedJobStateSetAside,
	}

	require.Equal(t, expected, states)
	require.Equal(t, int64(120), result.TotalCount)
	require.Equal(t, int64(50), asked)
	require.Equal(t, "purge-audit-log", *result.Nodes[0].Name)
	require.Equal(t, int64(3), result.Nodes[0].MaxAttempts)
}

func TestAnUndecodableBodyHasNoName(t *testing.T) {
	row := message(t, "garbled", "jobs-dead", 0, past)
	row.Body = []byte("not gob")

	var asked int64

	result, err := listjobqueue.Resolve(t.Context(), env([]db.DBListJobMessagesRow{row}, &asked), input())
	require.NoError(t, err)
	require.Nil(t, result.Nodes[0].Name)
}

func TestFirstIsClampedToThePageMax(t *testing.T) {
	var asked int64

	first := int64(10_000)
	clamped := input()
	clamped.First = &first

	_, err := listjobqueue.Resolve(t.Context(), env(nil, &asked), clamped)
	require.NoError(t, err)
	require.Equal(t, int64(500), asked)
}

func TestAJobOnItsLastAttemptIsRunningUntilItsTimeoutPasses(t *testing.T) {
	rows := []db.DBListJobMessagesRow{message(t, "last", "jobs", 3, future)}

	var asked int64

	result, err := listjobqueue.Resolve(t.Context(), env(rows, &asked), input())
	require.NoError(t, err)
	require.Equal(t, model.QueuedJobStateReceived, result.Nodes[0].State)
}
