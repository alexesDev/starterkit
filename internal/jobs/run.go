package jobs

import (
	"strings"
	"time"
)

type Outcome string

const (
	OutcomeSucceeded Outcome = "succeeded"
	OutcomeFailed    Outcome = "failed"
	OutcomePanicked  Outcome = "panicked"
)

type Duration int64

func (d Duration) Milliseconds() int64 {
	return int64(d)
}

func (d Duration) Formatted() string {
	return (time.Duration(d) * time.Millisecond).String()
}

const errorTextLimit = 1000

func errorText(err error) string {
	text := err.Error()
	if len(text) > errorTextLimit {
		text = strings.ToValidUTF8(text[:errorTextLimit], "")
	}

	return text
}

type Run struct {
	Job        string
	Outcome    Outcome
	StartedAt  time.Time
	FinishedAt time.Time
	Error      *string
}

func (r Run) Duration() Duration {
	return Duration(r.FinishedAt.Sub(r.StartedAt).Milliseconds())
}

func (r Run) ended(outcome Outcome) Run {
	r.Outcome = outcome

	return r
}
