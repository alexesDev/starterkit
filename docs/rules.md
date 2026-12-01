# Rules

The house rules for anything built from this kit. They are not style
preferences: each one exists because its absence cost somebody a day.

## Do not write comments

Not sparing ones, none. Code says what it does, and a comment beside it is a
second copy that goes stale and then lies. If something genuinely cannot be
understood without prose, the name or the shape is wrong — fix that instead.
When a comment really is warranted, the founder will ask for it.

This replaces the more common "keep comments minimal", which in practice means
every author decides their own case is the exception.

Package doc comments and `//go:generate` lines stay. So do the usage blocks at
the top of shell scripts and the notes in `.env.example` and `docker/`, which
are addressed to an operator choosing a value, not to a reader of code.

## Timestamps: `integer` in SQLite, `dbtime.Stamp` in Go, `Timestamp` in GraphQL

One rule in three parts. A reader who applies only one of them ends up worse
off than applying none.

### 1. Storage — `integer` unix seconds, in a STRICT table

Text datetime columns cost roughly double the storage — in the table *and* in
every index covering them — and buy no query speed. Measured over 500k rows on
`modernc.org/sqlite`, same data, same indexes:

| | integer | text datetime |
|---|---|---|
| table bytes | 7.9 MB | 15.5 MB (+96%) |
| index `(chan, d desc, id desc)` | 9.8 MB | 17.4 MB (+77%) |
| indexed range query | 94.7 µs | 86.5 µs (−9%, noise) |
| bulk insert | 430 ms | 521 ms (+21%) |

Doubling an index doubles the pages it occupies, and that becomes real I/O the
moment a table outgrows the page cache. So: `integer`, and every table stays
`STRICT` for the type enforcement it gives back.

```sql
create table users (
  last_signin_at integer,
  created_at integer not null
) strict;
```

Because the columns are written rather than defaulted, `app.Now()` is the one
clock in the system, and a case that stores a time declares `Now()` on its
`Env`. That is what makes the tests deterministic.

### 2. Go — a sqlc `overrides` wildcard maps every time column to `dbtime.Stamp`

The bare `int64` sqlc would otherwise generate is exactly the meaningless
primitive the "meaning lives in types" rule forbids. `dbtime.Stamp` embeds
`time.Time`, so `Format`, `Before` and `Unix` work on it directly and only
handing it to something demanding a literal `time.Time` needs `.Time`.

The `column:` key takes a wildcard for the table part, so this is four lines of
configuration rather than one entry per table:

```yaml
overrides: &overrides
  - column: "*.created_at"
    go_type: &stamp
      import: "starterkit/internal/dbtime"
      type: "Stamp"
  - column: "*.last_signin_at"
    nullable: true
    go_type:
      import: "starterkit/internal/dbtime"
      type: "Stamp"
      pointer: true
```

`emit_pointers_for_null_types: true` is on in every sqlc block, so a nullable
column is `*string` or `*int64` rather than `sql.NullString` — a two-field
struct standing in for a value that may be absent is the same
primitive-needing-an-explanation the types rule rejects. A nullable *overridden*
column needs its own entry with `nullable: true` and `pointer: true`, which
generates `*Stamp`.

Two traps, both found the hard way, and `internal/db/list_queries.sh` fails the
build on each:

**A wildcard override is schema-wide, so the schema has to be uniform.** One
`datetime` column left anywhere and the wildcard claims `Stamp` for a field
whose column holds text: `Scan` fails, and `Value` would write an integer into a
text column. Every table is STRICT, the queue's included, and every time column
is `integer` except the queue's: its schema comes from goqite, its timestamps are
`text` and named `created`/`updated`/`timeout`, outside the `_at`/`_date`
convention, so no override matches them and no Go code reads them.

**The override list is manual and silent when forgotten.** Add `revoked_at`,
`deleted_at` or `valid_from` without its own entry and sqlc generates `int64`
with no complaint. The check scans `db/schema.sql` for columns ending in `_at`
or `_date`, requires each to be `integer`, requires its table to be STRICT, and
requires a matching `overrides` entry.

### 3. GraphQL — one `Timestamp` object type, zero resolvers

Formatting is the backend's job, not the client's. The naive version of that —
`createdAt(format: String): String` — binds to a method per field per model, so
every new time field is another hand-written resolver. Instead there is one
object type, declared once and bound onto `Stamp`:

```graphql
type Timestamp @goModel(model: "starterkit/internal/dbtime.Stamp") {
  unix: Int64!
  formatted(layout: String! = "2006-01-02T15:04:05Z07:00"): String!
}
```

and any field that is a time simply says:

```graphql
createdAt: Timestamp!
lastSignInAt: Timestamp
```

gqlgen binds object fields to methods on the bound struct and passes the
arguments through, so the generated executor reads `obj.Unix()` and
`obj.Formatted(fc.Args["layout"].(string))` — and `schema.resolvers.go` gains
**nothing**. `unix` needs no method at all; it is promoted from the embedded
`time.Time`. `Format` is the only name `time.Time` offers, so `Stamp` carries
the rename:

```go
func (s Stamp) Formatted(layout string) string {
	return s.Format(layout)
}
```

The schema default is the Go layout for RFC3339, so a client asking for bare
`formatted` gets ISO — which is the point: $mol consumes ISO directly, with no
parsing and no date library on the client.

```graphql
createdAt { formatted }                          # 2026-08-10T09:30:15Z
createdAt { formatted(layout: "02.01.2006") }    # 10.08.2026
createdAt { unix }                               # 1786440615
```

`layout` is Go's reference layout — an unfamiliar shape if you have only ever
written `DD.MM.YYYY`, and worth knowing it is written once per screen and never
again. A `Timestamp` that is absent is `null`, carried by the nullable field and
the `*Stamp` behind it; there is no sentinel to interpret.

This is the same win as the sqlc wildcard: declared once, applies to every
timestamp in the API. And because `Stamp` is ours, its method set is ours — a
method added there becomes a field available on every time in the schema at
once, which binding to `time.Time` directly could never do.

**Known limitation: `Stamp` is always UTC**, so `formatted` renders UTC. That is
fine for an operator panel and wrong for an end-user product in more than one
timezone. The extension point is an argument beside `layout`, resolved by a
second method on `Stamp` — not by moving formatting to the client, which is the
thing this rule exists to prevent.

## Nothing exists that does nothing

A field nobody reads, a control that cannot be clicked, a URL argument that
outlives its page, a job nobody enqueues, a logger that drops what it is given.
Delete it or make it work, in the change that noticed it — never "later". Most
defects found by opening an app are one of these.

## Meaning lives in types and configuration, not in primitives and literals

A function returning a bare `string` whose meaning you would have to explain
returns a named type instead. A value an operator might want to change is
configuration, not a constant. A path that belongs to another component is
answered by the server, not compiled into the client.

Together with the no-comments rule these compose: with no prose to lean on, a
misleading signature can only be fixed by naming it.

## Everything in English

Code, comments, docs, commit messages, the panel's UI copy. The one exception
is a sentence a service says to a person in another language, and it lives in
`internal/texts` (below).

## What a person reads lives in `internal/texts`

Every sentence a service says to a person is a method on `texts.Catalog`: a
chat message, a button label, a web page, an email body. Each language is an
unexported type that implements `Catalog`, and `texts.Russian()` returns one.
Code that speaks declares `Texts() texts.Catalog` on its `Env`, and `app`
answers it. Log lines, errors, metric labels and audit details are not texts
and stay in English.

- One method is one whole message. The call site never joins a text to
  anything, because word order belongs to the language.
- The method name is the translator's note: `<Surface><Situation>`, in English,
  and exact. `SeatPromptSpent`, not `SeatAlreadyTaken`.
- Every value a sentence mentions is a parameter of a named type declared in
  `texts`, counts included.
- A plural is a `russianPlural` of whole phrases, picked by
  `golang.org/x/text/feature/plural`, and it never panics on a negative count.
- `TestRussian` calls every method and snapshots what it said with cupaloy. A
  method left out of the test fails it by name.
- `gosmopolitan` fails the lint on a Cyrillic string literal outside
  `internal/texts`, tests included.

There are no message files, no string keys, no generate step and no global
catalog. A second language arrives with its own type, a `For` that picks the
catalog for a reader, and a default-language setting, all in one change and
none of it before.

The worked example, the plural helper, the test and the reasons are in
[texts.md](texts.md).

## An external system's error body is never logged whole

When a call to another system fails, the log line names the status and at most
one capped line of what came back:

- **An expected status logs no body.** A conflict, a not-found, a rate limit —
  the status already says everything the reader needs, and the code that
  expected it decides what happens next.
- **Any other status logs the body's first line, cut to 200 bytes.**
  Enough to tell a misconfiguration from an outage, not enough to carry a
  document.

The reason is one sentence: a response body is written by somebody else, and it
can carry other people's data, a token, or the request echoed back into a log
that far more people can read than could read the response. A cap does not make
the line safe, it makes the leak small and the line readable; the expected
statuses carry no body at all because they are the common case, and the common
case is where a leak repeats.

The helper reads no more of the body than it can use, keeps the first line, and
cuts it on a character boundary:

```go
const errorBodyLimit = 200

func errorBodyLine(resp *http.Response) string {
	head, err := io.ReadAll(io.LimitReader(resp.Body, errorBodyLimit*4))
	if err != nil && len(head) == 0 {
		return "unreadable body: " + err.Error()
	}

	line, _, _ := strings.Cut(string(head), "\n")
	line = strings.TrimSuffix(line, "\r")

	if len(line) > errorBodyLimit {
		line = strings.ToValidUTF8(line[:errorBodyLimit], "")
	}

	return line
}
```

The same goes for the error value: `fmt.Errorf("... %s", body)` puts the body in
every log line that error reaches, so the error carries the status and the
capped line, never the body, and whoever logs the error logs it once. The HTTP
delivery sketched in [jobs-and-cron.md](jobs-and-cron.md) shows the helper in
place.

## Go error style

Two lines, never inline:

```go
err := doSomething()
if err != nil {
```

## Multiline params go in a named variable

Never inlined into the call, so the call site reads as one line:

```go
banParams := db.DBInsertUserBanParams{
	UserID:   input.UserID,
	BannedBy: actor,
	Reason:   reason,
}

_, err = env.DBInsertUserBan(ctx, banParams)
if err != nil {
```

Not `env.DBInsertUserBan(ctx, db.DBInsertUserBanParams{` with the fields
trailing after it and `})` closing the call. A single-line literal inline is
fine.

## A function body goes on its own lines

Three lines minimum, even for a one-line accessor:

```go
func (a *app) AuditRetention() time.Duration {
	return a.config.AuditRetention
}
```

Not `func (a *app) AuditRetention() time.Duration { return a.config.AuditRetention }`.
Packed bodies invite gofmt to align a whole run of them into a column, and then
adding one line to any of them reflows the rest into the diff.

## Other Go rules

- `errors.As` / `errors.Is`, never a bare type assertion on an error
- no shadowing — pick a different name
- `for i := range limit`
- `strconv` over `fmt.Sprintf` for numbers
- initialisms capitalised: `wrapHTML`, not `wrapHtml`
- run `gofmt -w .` and `go test ./...` after changes

## SQL

Lowercase keywords. `select * from users where id = ?;`

## Naming — sqlc queries

Every query is `DB`-prefixed. Cardinality is a reading concern, because a
write's verb already says what it does — nobody asks whether `DBInsertUser`
returns one row or many. So the rule keys on which file the query is in, and
`internal/db/list_queries.sh` enforces it:

| File | Kind | Name |
|---|---|---|
| `queries.read.sql` | `:one` | `DBGet…`, or `DBCount…` where that is the verb |
| `queries.read.sql` | `:many` | `DBList…` |
| `queries.write.sql` | any | `DB…` — prefix required, verb of your choosing |

`DB` also keeps the storage namespace clear of the command methods on `app`,
which are named after the schema field they serve.

## Naming — resolvers and cases

Resolvers are thin adapters named after the schema field. Case packages are
`<verb><noun>` (`banuser`), one directory each.

## A case package is for logic, not for a query

If a resolver would only forward to one sqlc method, put the method on
`graph.Env` and call it from the resolver. A `Resolve`/`Count` pair that just
wraps `env.DBCountUsers(ctx)` adds a package, a mock and an indirection to say
nothing — and the admin check that protects it already happened at the
namespace.

A case earns its package when it has something to decide: validation, an
ordering, a fallback, more than one write, a domain failure worth naming.
`listauditlog` keeps one because it turns the page arguments into a keyset
query and cuts the probe row off the answer; `purgeauditlog` keeps one because retention `<= 0` means do nothing;
`notifyuserbanned` keeps one because a user unbanned between the enqueue and
the run is an answer rather than a failure.

## Plain code for each entity; shared code only for mechanics

Every entity gets its own plain code: its own case per action, its own queries,
its own resolvers, written out even when it looks like the neighbour's. There
is no generic CRUD layer — no `Repository[T]`, no reflection over sqlc rows, no
handler that serves "any entity" from a table of callbacks. A new entity is
made by copying the closest one and changing what differs.

It is the Go way, stated by the language's own proverbs: *a little copying is
better than a little dependency*, and *clear is better than clever*. The reasons
it holds here:

- **What differs is the point.** Two entities share their shape and differ in
  who may act, what is audited, which checks refuse with an `ErrorPayload`,
  what happens after commit. A generic layer either grows a parameter or a
  callback for each of those, or hides them; both make the one thing a reader
  came for harder to find.
- **The repetitive part is already generated.** sqlc writes the queries' Go,
  gqlgen the resolvers' plumbing, moq the mocks. What is left by hand is the
  case, and the case is where entities differ.
- **Plain code is cheap to change.** A rule changed for one entity is changed
  in its files and nowhere else; nobody has to prove the shared layer still
  serves the other twenty. Whoever writes the next case — a person or a model —
  copies a working neighbour and reads its narrow `Env` to see what it touches.

**What is shared:** mechanics that are the same for every entity and decide
nothing about any of them — paging and cursors, timestamps, error
classification, configuration reading, the job runner. Those live in one
package each and every entity calls them in a line.

**When copying stops being cheap** — dozens of near-identical entities, one
rule that has to change in all of them — the answer is a generator that writes
the plain files, not a generic layer that runs them.

## A list field is a connection: `nodes` plus `totalCount`

A field that answers with several of something returns a connection object —
`nodes: [Thing!]!` beside `totalCount: Int64!` — never a bare list:

```graphql
type UsersConnection {
  totalCount: Int64! @goField(forceResolver: true)
  nodes: [AdminUser!]!
  pageInfo: PageInfo!
}

type AdminQuery {
  users(first: Int64, after: Cursor): UsersConnection!
}
```

The shape is what lets a caller pay for the count only when it shows one —
`totalCount` is a forced resolver, so a page that only scrolls never runs
`count(*)` — and what gives a later filter or sum a place to live without
breaking every existing query. `nodes` and `pageInfo` come from one keyset
query: the field resolver runs the list case with `first` and `after`, and
`internal/page` cuts the probe row and fills `pageInfo`.

A filter argument belongs on the connection field and binds both the page and
the count: `agents(filter: …) { totalCount nodes }` counts what it lists,
never more. The plumbing is gqlgen's `@goExtraField`:

```graphql
type AgentsConnection
  @goExtraField(name: "Filter", type: "*myproject/internal/graph/model.AgentsFilterInput") {
  totalCount: Int64! @goField(forceResolver: true)
  nodes: [Agent!]!
  pageInfo: PageInfo!
}
```

The list case applies the filter to its page and leaves it on the connection's
`Filter` field, and the `totalCount` resolver reads `obj.Filter` and applies it
to its own query. One generated field carries the argument down, so the count
and the list cannot disagree. A bare `[Thing!]!` hardwires "all of it, always" into every
caller, and the day a count or a page is needed the field's type has to
break; the connection costs two lines on day one and nothing after.

## A mutation takes one `input` and returns a union with `ErrorPayload`

Both halves of the shape are the convention, and the first mutation added to a
new project is exactly where it gets broken.

**One argument, named `input`, of a dedicated `XInput` type** — never a list of
loose scalar arguments. Adding a field is then a change to one input type
rather than a new argument on the field, so a mutation can grow without every
caller's query text changing and without the resolver signature moving.

**A union of the success payload and `ErrorPayload`** — never a bare payload,
never a nullable one:

```graphql
input BanUserInput {
  userId: Int64!
  reason: String!
}

type BanUserPayload {
  userId: Int64!
}

union BanUserOrErrorPayload = BanUserPayload | ErrorPayload

type AdminMutation {
  banUser(input: BanUserInput!): BanUserOrErrorPayload!
}
```

**Infrastructure failure is an `error`. Domain failure is an `ErrorPayload`
with a nil error.** An input the domain rejects is a normal answer the UI
renders, not a 500 — and the union is how that rule reaches the wire. A domain
failure is a value the union carries; GraphQL's top-level `errors[]` is left for
transport and programming failures, which is what it is for.

What it buys the client: the payload switch on `__typename` is exhaustive, so a
client cannot forget to handle the failure branch, and a new failure mode
arrives as a typed member rather than as an untyped string somebody has to
parse. `ErrorPayload.byFields` carries validation failures keyed by input field,
so a form puts each message under the control that caused it.

`signOut` is the one mutation in the kit that does not follow this: it takes no
input and has no domain failure — there is nothing to reject — so it returns
`SignOutPayload!` directly. A mutation with an input follows the shape.

## A repeated tool argument is described once, by where its value comes from

When several MCP tools take the same argument, each one describes it in a
single line: where the value comes from and which form is preferred —
`Note path from a search result. Preferred over pid.` The longer
explanation lives in exactly one place, the tool that produces the value or
the server's `instructions` manual, and is never copied into every tool. A
model pays for every copy on every request: eight tools repeating one
paragraph about note references cost a knowledge base about 1.3k tokens per
call. A wrong value is caught by the error, and the error says what to pass
instead.

## An MCP tool refuses a parameter it does not know

An MCP tool refuses a parameter it does not know: the error names it, the
nearest valid name by spelling, and lists the tool's parameters with their
descriptions. Every MCP tool error says what to do next. Silence is the failure:
a handler that reads each argument by name with a default turns a misspelt one
into the default. `tg_send` given `topic_id` for `thread_id` posted a job
vacancy into a group's General instead of its HR topic.

The check is one piece, in front of every tool, never one `if` per tool: a tool
added tomorrow has it the day it is registered. How it looks here is in
[mcp.md](mcp.md#a-tool-refuses-an-argument-it-does-not-know).

## The transaction boundary is the command method on `app`

A transaction begins and ends in the command method on `app` — never in a
resolver, never inside a case's `Resolve`. The resolver is a thin adapter, the
case is pure logic against its narrow `Env`; neither knows transactions exist.

The mechanism is one generic helper, `runInTx` in `cmd/server/commands.go`:

```go
func runInTx[O any](ctx context.Context, a *app, fn func(context.Context, *app) (O, error)) (O, error) {
	var out O

	err := a.WithTransaction(ctx, func(txCtx context.Context, env *app) error {
		var txErr error

		out, txErr = fn(txCtx, env)

		return txErr
	})

	return out, err
}
```

It wraps `a.WithTransaction`, committing exactly when `fn` returned no error.
Every command method that writes wraps its case in three lines:

```go
func (a *app) BanUser(ctx context.Context, input banuser.Input) (banuser.Payload, error) {
	return runInTx(ctx, a, func(txCtx context.Context, env *app) (banuser.Payload, error) {
		return banuser.Resolve(txCtx, env, input)
	})
}
```

`banuser.Resolve` reads a user, inserts a ban, and enqueues a notice — three
calls on its `Env` — without once mentioning a transaction. That is the point
of the shape: the case receives the transactional `*app` as its `Env` through
`runInTx`'s closure, so every `Env` method it calls is already inside the same
transaction without the case ever seeing a `Tx` type. A second write added to
the case later is atomic with the first by construction, not by remembering to
pass anything through.

The failure mode this prevents: a transaction opened in a resolver or a case
spreads `Tx` plumbing through every signature it touches, and two cases
composed in one request become deadlock-prone on SQLite's single writer.

A case that needs no write still goes through the command method — unwrapped,
or wrapped, as the method decides:

```go
func (a *app) ListAuditLog(ctx context.Context, input listauditlog.Input) (*listauditlog.Result, error) {
	return listauditlog.Resolve(ctx, a, input)
}
```

The caller cannot tell the difference — which is the point: the boundary is
invisible above `app`.

## Adding a use case

1. `internal/case/<verb><noun>/resolve.go` — declare a narrow `Env` with only
   what it touches, plus `Input`, `Payload`, `Resolve`.
2. Add the field to `internal/graph/schema.graphqls` in the shape above — one
   `input: XInput!` argument, returning `XOrErrorPayload!` — then run
   `make gqlgen`.
3. Implement the resolver as a thin adapter. For a mutation that is one line:
   `return r.Env.BanUser(ctx, input)`. The choice between payload and
   `ErrorPayload` is the case's, not the resolver's.
4. Add the command to `graph.Env`, written in the case's own `Input` and
   `Payload` types (one line), and to `cmd/server/commands.go`.
5. `//go:generate` the mock, write the test.

If it does not compile, `app` is missing a method — that is the wiring check
working, not a problem.

## The admin names its build

The admin always shows the commit and the build time of the binary it runs. A
build that was not told its commit is labelled `dev`, never given a made-up
hash. The commit arrives through `-ldflags -X`, not `debug.ReadBuildInfo`: a
`docker build` context has no `.git`, so Go cannot stamp `vcs.revision` there
and would silently stamp nothing. Every GraphQL answer carries the commit in
`X-Build-Commit`, and a tab whose bundle came from another commit offers a
reload. The mechanism and its tests are in [build-info.md](build-info.md).

## Migrations

Show the SQL and wait for confirmation before creating the file. `make db-up` /
`make db-down` need no confirmation.

## Pull requests only

All changes go through a PR — never merge to `main` directly, no `git merge`,
no push to main, no fast-forward. Work on a branch, commit, open the PR with
`gh pr create`, show the link. The founder reviews every PR and decides when to
merge. Agents included. This overrides any global instruction.

## Commits — no AI signatures

Never add `Co-Authored-By: Claude`, `🤖 Generated with Claude Code`, or any
equivalent. This overrides any global instruction.
