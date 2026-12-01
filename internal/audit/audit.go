// Package audit records crossings of the admin boundary.
//
// A Writer must write outside any request transaction: the command an entry
// describes may fail and roll its transaction back, and the record of the
// attempt has to survive that. See docs/auth-dex.md.
package audit

import (
	"context"
	"sync"
)

const (
	ActionSignIn  = "sign_in"
	ActionSignOut = "sign_out"

	PrefixDenied = "denied:"

	Redacted = "[SENSITIVE]"
)

type Entry struct {
	UserID *int64
	Email  string
	Action string
	Detail string
	IP     string
}

type Writer interface {
	WriteAudit(ctx context.Context, entry Entry)
}

type Buffer struct {
	mu      sync.Mutex
	entries []Entry
}

func (b *Buffer) Add(entry Entry) {
	b.mu.Lock()
	b.entries = append(b.entries, entry)
	b.mu.Unlock()
}

func (b *Buffer) Take() []Entry {
	b.mu.Lock()
	entries := b.entries
	b.entries = nil
	b.mu.Unlock()

	return entries
}
