# Background jobs and cron

Two mechanisms with different jobs: [goqite](https://github.com/maragudk/goqite)
runs work, cron schedules it. Neither needs Redis or a broker — the queue is a
table in the same SQLite file.

## Why the queue lives in the application database

Because an enqueue can then be part of the transaction that caused it:

```go
func (a *app) EnqueueJob(ctx context.Context, id string, payload any, priority int) error {
	// ...
	txEnv := a.txEnvFromCtx(ctx)
	if txEnv != nil {
		_, err = goqitejobs.CreateTx(ctx, txEnv.currentTx, a.queue, id, msg)
	} else {
		_, err = goqitejobs.Create(ctx, a.queue, id, msg)
	}
}
```

Enqueue inside a mutation and the job and the row it is about commit or roll
back together. With an external broker that is a distributed-transaction
problem; here it is free.

The kit demonstrates it end to end. `banuser` declares a port on its `Env`:

```go
EnqueueUserBannedNotice(ctx context.Context, userID int64) error
```

`app` implements it in one line, and because the ban runs inside `runInTx` the
notice is enqueued on the same transaction. A ban that rolls back sends nothing;
a ban that commits cannot fail to send. `cmd/server/tx_test.go` asserts both
halves.

The queue gets its own connection pool, so polling does not wait on the app's
single write connection. SQLite's write lock is still shared, so a poll can wait
behind an open transaction — separate pools, one lock. See
[data-layer.md](data-layer.md).

## Registering a job

`internal/jobs.Register` is the typed seam:

```go
jobs.Register(a, jobNotifyUserBanned, func(ctx context.Context, params notifyuserbanned.Input) error {
	return notifyuserbanned.Resolve(ctx, a, params)
})
```

It registers the handler and nothing else: enqueueing is a port the case
declares on its own `Env`, as `banuser` does above. The generic parameter exists only to unmarshal the payload — it is not a disguised
runtime type assertion. The handler closes over a typed `env`, so a job whose
`Env` `app` does not satisfy fails to compile.

A job that writes must open its own transaction — there is no request middleware
out here:

```go
jobs.Register(a, jobPurgeAuditLog, func(ctx context.Context, _ struct{}) error {
	return a.WithTransaction(ctx, func(txCtx context.Context, env *app) error {
		return purgeauditlog.Resolve(txCtx, env)
	})
})
```

Retries, timeouts and the at-least-once guarantee come from goqite:
`MaxReceive: 3`, `Timeout: 5 * time.Minute`, with the timeout extended while a
handler runs. **A handler must be safe to run twice.**

### Every run leaves a row

`Register` also writes one row to `job_runs` for every run, whatever ended it:
the job's name, `succeeded`, `failed` or `panicked`, when it started and
finished, how long it took in milliseconds, and the error text cut to 1000
bytes. A payload that does not decode is a failed run. A panic is recorded and
then panics again, so goqite still sees it and logs it.

The row is written after the handler returns, outside its transaction, on a
context the job's cancellation does not reach. A run whose row cannot be
written still ends the way it would have: the write's failure is logged and
counted in `starterkit_job_runs_unrecorded_total{job}`, and the job's own
result is untouched.

This is what the queue cannot keep. goqite deletes a message when its handler
succeeds and keeps no error text when it fails, so `job_runs` is the only place
a finished run is still visible. The rows are bounded by `purge-job-runs`
(below).

A job that fails all three receives stays in the table and never runs again;
`starterkit_jobs_dead{reason="exhausted"}` counts it
([metrics-and-shutdown.md](metrics-and-shutdown.md)). goqite reports a failed
run through its one `Info` method, so `jobLog` logs any line that carries an
`error` at Warn, and the rest — a job started, a timeout extended — at Debug.

A write a job makes through its transaction's `env` is in that transaction. An
audit entry is the exception, because it must survive the job failing: inside a
`WithTransaction` with no request in scope, `WriteAudit` buffers on the
transaction and the entries are written once it has committed or rolled back.
Writing it at once would wait on the single write connection the job's own
transaction is holding.

## A job nobody registered

goqite panics outside its own `recover` when it receives a job whose name has
no handler, and a panic in its goroutine ends the process. A deploy that
renames or deletes a job with messages still queued would crash-loop on start.

So before the runner starts, `deadletterjobs` reads every queued message,
decodes its job name, and moves any that no handler is registered for — or
that cannot be decoded at all — to the `jobs-dead` queue, which nothing reads.
Each one is logged at Warn with its id and name, and
`starterkit_jobs_dead{reason="set_aside"}` counts them. Nothing is deleted: to
run them after all, register the handler again and move them back with
`update goqite set queue = 'jobs' where queue = 'jobs-dead';`.

## Cron

`internal/cronjobs` wraps `robfig/cron/v3` with two things it lacks:

- **Overlap suppression.** A tick is dropped if the previous run of the same job
  is still going, rather than letting two copies race for the single write
  connection.
- **Panic recovery**, so one bad job does not take the scheduler down.
- **Outcome metrics**: every run reports to `MetricsRecordCronRun`, which
  counts a failure or stamps the last success
  ([metrics-and-shutdown.md](metrics-and-shutdown.md)). A panic counts as a
  failure.

```go
func (a *app) registerCronJobs() error {
	return a.cronRunner.Add(cronjobs.Job{
		ID:   jobPurgeAuditLog,
		Spec: a.config.AuditPurgeSpec,
		Run: func(ctx context.Context) error {
			return a.EnqueueJob(ctx, jobPurgeAuditLog, struct{}{}, 0)
		},
	})
}
```

Note what the cron job does: it *enqueues*, it does not work. Keeping the
scheduler free of the work means a slow job cannot delay the next tick of
anything else, and the job gets the queue's retry behaviour for free. That split
is the pattern worth copying.

## The jobs

| Job | What it is |
|---|---|
| `purge-audit-log` | Cron enqueues it on `STARTERKIT_AUDIT_PURGE_SPEC` (default 04:00); the job deletes `audit_log` rows older than `STARTERKIT_AUDIT_RETENTION` (default 30 days), then returns the freed pages to the file. Setting the retention to `0` disables the purge. |
| `purge-job-runs` | Cron enqueues it on `STARTERKIT_JOB_RUNS_PURGE_SPEC` (default 04:45); the job deletes `job_runs` rows that finished longer ago than `STARTERKIT_JOB_RUNS_RETENTION` (default 14 days), then returns the freed pages to the file. Setting the retention to `0` disables the purge. |
| `backup-database` | Cron enqueues it on `STARTERKIT_BACKUP_SPEC` (default 03:30) unless `STARTERKIT_BACKUP_KEEP` is `0`; the job copies the database with `VACUUM INTO` and keeps the newest copies. See [data-layer.md](data-layer.md). |
| `notify-user-banned` | Enqueued inside the transaction that writes the ban, with an idempotency key minted by that enqueue. The job loads the user and the ban and hands the notice and the key to `internal/notifier`. A user deleted or unbanned between the enqueue and the run is the answer, not a failure. |

## A call that creates something elsewhere carries an idempotency key

A handler that only reads and writes this database is safe to run twice by
being careful. A handler that asks another system to *create* something — send
a message, open a ticket, charge a card — is not, because the other system
remembers the first call even when this process does not. The kit's
`notify-user-banned` job is the worked example, and four things make it safe:

**The key is born with the intent, in the same transaction.** The enqueue mints
it, and it travels in the job's payload:

```go
func (a *app) EnqueueUserBannedNotice(ctx context.Context, userID int64) error {
	notice := notifyuserbanned.Input{
		UserID: userID,
		Key:    notifier.NewIdempotencyKey(),
	}

	return a.EnqueueJob(ctx, jobNotifyUserBanned, notice, 0)
}
```

Because the payload is a row in the same SQLite file, the key commits with the
ban or rolls back with it, and every redelivery of that row reads the same key.
A key minted inside the handler would be a new key on every run, which is the
same as no key. `cmd/server/tx_test.go` redelivers a message and asserts the key
did not change.

**The key is handed to the delivery.** The case passes `input.Key` to
`NotifyUserBanned`, and the kit's notifier writes it to the log beside the
notice. `internal/case/notifyuserbanned/resolve_test.go` fails the first
delivery and asserts the retry carried the same key, not a fresh one.

**The key goes to the other side.** A real delivery replaces the log line with
a call, and the call sends the key where the other system dedupes. For an HTTP
API that accepts one, that is an `Idempotency-Key` header, and a repeated key
gets the original result instead of a second message:

```go
func (n *Notifier) post(ctx context.Context, key IdempotencyKey, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, string(n.endpoint), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", string(key))

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("outcome of %s is unknown, a retry resends the same key: %w", key, err)
	}
	defer resp.Body.Close()

	status := strconv.Itoa(resp.StatusCode)

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusConflict, resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusTooManyRequests:
		return errors.New("refused " + string(key) + " with status " + status)
	default:
		return errors.New("refused " + string(key) + " with status " + status + ": " + errorBodyLine(resp))
	}
}
```

An API that does not take such a header needs the key put wherever it does
dedupe — a message id, a reference field — and if there is no such place, the
call is not safe to retry and the job must say so.

**A timeout is "unknown", not "failed".** A call that timed out may have
succeeded — the request arrived, the response was lost. So it returns an error
that says the outcome is unknown, the handler returns it, and goqite redelivers
the same message after its timeout, carrying the same key. What the handler must
not do is treat the timeout as a clean failure and create the thing again under
a new key, or roll back state that says the intent exists. The test for it is a
stub server that accepts the request, never answers, and dedupes by key: after
the retry it must hold one record, not two.

**A refusal is an error too, and its body is not logged whole.** A conflict
(another attempt with the key is still in flight), a not-found or a rate limit
carries no body; any other refusal carries one capped line of it — see the rule
in [rules.md](rules.md).

Goqite's `MaxReceive: 3` bounds the retries. A notice whose delivery times out on
every attempt is dropped after the third, and the job's failure counter in
`starterkit_jobs_finished_total` is where that shows. A job that must never be
dropped needs a row that records the outcome, not more retries.

## The System pages

The admin panel's System section shows both mechanisms, read-only:

- **Cron jobs** lists every job added to `cronjobs.Runner`, its spec and its
  next run, from `Runner.Schedule()` — robfig's own entries, nothing stored.
  A job disabled by its config (`STARTERKIT_BACKUP_KEEP=0`) is never added, so
  it is not listed. Each row also shows the job's last run from `job_runs`,
  matched on the job's name: when it started, its outcome, how long it took,
  and its error on a line of its own. In the kit a cron tick enqueues the job
  of the same name, so this is the outcome of the work, not of the enqueue. A
  job with no row yet says "Not run yet".
- **Job queue** lists the newest rows of the `goqite` table, both queues, with
  a state the case `listjobqueue` derives from `queue`, `received` and
  `timeout`: waiting (never received), running or awaiting retry (received,
  still hidden — a job on its last attempt included), retry due (received,
  visible again), failed out of attempts (`received >= MaxReceive` and
  visible) and set aside (`jobs-dead`). Last update is the row's `updated`,
  which goqite bumps on every receive and timeout extension. Under the queue,
  **Recent runs** lists the newest `job_runs` rows, newest first: the
  finished and failed runs the queue no longer holds.

What the pages still cannot show: goqite does not tell "running" apart from
"failed, waiting out its timeout" — both are a received row whose timeout has
not passed. The failure itself is in Recent runs.

## Shutdown

The job runner has its own context. SIGTERM cancels the context cron runs its
enqueues with, so a tick during the drain enqueues nothing, and it starts the
HTTP drain; jobs keep running through it. The runner's
context is cancelled only after the HTTP server has shut down, and `run` waits
for the runner — and so for every job in flight — before it closes the
database. A job that is cut short is redelivered. See
[metrics-and-shutdown.md](metrics-and-shutdown.md).
