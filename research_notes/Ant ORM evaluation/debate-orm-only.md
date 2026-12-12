# Debate: pure ORM for the event store — no raw SQL anywhere

**Position:** the event store's PostgreSQL-specific statements should be redesigned as typed ant
calls. No `ant.Raw`, no `ant.SQL`, no `ant.SQLCond`, no `ant.FromRaw`, no `ant.RawFile` in
`internal/` or `pkg/`.

Checked against the v0.7.0 tag (source, not the hosted docs, which still say "the latest release is
v0.6.0" — <https://skudra.net/reference/compatibility>) and against this repository at its current
commit. Every ant API named below was verified in the v0.7.0 source or in the docs the source
links to; anything unverified is marked as such.

---

## 0. The claim in one paragraph

The debate is not "SQL good, ORM bad". It is: **the migration deletes sqlc, and sqlc is the only
static checker of SQL text this repository has.** If four statements stay raw, the repository ends
up with *unchecked* SQL and *no* tool that can check it — ant's own vet tool says so in as many
words ("It does not look inside strings passed to `ant.Raw`, `ant.SQL` and the like",
<https://skudra.net/tooling/antvet>). Meanwhile every one of the four statements has a typed
equivalent that preserves the guarantee it exists for, and two of them (the append lock and the
subscriber lock) get *better* diagnostics as a side effect. The redesign costs latency on one
transition (idle → busy) and nothing else; it removes a statement from the write path and a
long-lived connection. That is a good trade for a template.

---

## 1. What "pure ORM" concretely means for these files

### 1.1 Every statement in `eventstore.sql` has a typed form

All 19 named queries in `internal/repo/persistent/queries/eventstore.sql` (19 of the repository's
54 across six files) map to ant calls. Verified APIs, v0.7.0:

| Today (`eventstore.sql`) | ant | Evidence |
| --- | --- | --- |
| `LockEventStore` — `pg_advisory_xact_lock` (:4-5) | `db.StoreLocks.Where(ant.Eq(&StoreLocks.ID, 1)).ForUpdate().Single(ctx)` | `ForUpdate` on `Query[T]`: [query.go:171-178](https://github.com/skudra-go/ant/blob/v0.7.0/query.go#L171) |
| `StreamVersion` — `COALESCE(MAX(stream_version),0)::integer` (:7-10) | `ant.MaxOf(ctx, db.Events.Where(ant.Eq(&Events.StreamID, id)), &Events.StreamVersion)` → `int32`, **zero over no rows**, which is what `COALESCE` was for | [aggregates](https://skudra.net/queries/aggregates-and-grouping): "Over no rows these calls return zero, not `NULL`" |
| `AppendEvent` … `RETURNING position` (:12-15) | `db.Events.Insert(ctx, e)` then read `e.Position` | [insert](https://skudra.net/writing/insert): "`Insert` writes new entities and fills in generated keys" |
| `ReadStream` (:17-21) | `db.Events.Where(ant.Eq(&Events.StreamID, id), ant.Gt(&Events.StreamVersion, after)).OrderBy(&Events.StreamVersion).All(ctx)` | [conditions](https://skudra.net/queries/conditions), [ordering](https://skudra.net/queries/ordering-and-paging) |
| `ReadAll` incl. `NOT LIKE '\_%'` (:26-32) | `db.Events.Where(ant.Gt(&Events.Position, after), cond).OrderBy(&Events.Position).Limit(n).All(ctx)`, `cond = ant.Not(ant.Like(&Events.StreamID, `\_%`))` built with `When` for the scratch flag | `ant.Like` renders `name LIKE $1` with the pattern bound, so Postgres' default backslash escape still applies — [conditions](https://skudra.net/queries/conditions); `When`: [composing](https://skudra.net/queries/composing) |
| `NotifyEvents` — `pg_notify` (:34-36) | **deleted**; see §3 | — |
| `GetSnapshot` / `PutSnapshot` (:38-50) | `Single(ctx)` / `Upsert(ctx, snap, ant.OnConflict(&Snapshots.StreamID))` | [upsert](https://skudra.net/writing/upsert-and-merge) |
| `InsertClaim` — conditional `ON CONFLICT … DO UPDATE … WHERE` (:54-59) | `Upsert(ctx, c, ant.OnConflict(&Claims.Scope).And(&Claims.Value).DoNothing())` returns `wrote bool`; on `false`, read the owner and compare | `DoNothing` "keeps the existing row and reports `false`"; composite conflict target via `.And(...)` — [upsert](https://skudra.net/writing/upsert-and-merge) |
| `ReleaseClaim` / `ClaimOwner` (:61-68) | `Where(...).Delete(ctx)` / `Where(...).Single(ctx)` → `ant.ErrNotFound` replaces `pgx.ErrNoRows` | [errors](https://skudra.net/tooling/errors) |
| `EnsureCheckpoint` (:70-73) | `Upsert(ctx, cp, ant.OnConflict(&Checkpoints.Name).DoNothing())` | as above |
| `EnsureCheckpointAtHead` — `INSERT … SELECT COALESCE(MAX(position),0)` (:75-79) | `ant.MaxOf(...)` then the same `Upsert(…DoNothing())`; §4.3 notes the one semantic difference | — |
| `GetCheckpoint` (:81-84) | `Single(ctx)` | — |
| `AdvanceCheckpoint` — compare-and-set, `:execrows` (:88-91) | `Where(ant.Eq(&Checkpoints.Name, n), ant.Eq(&Checkpoints.Position, from)).Update(ctx, ant.Set(&Checkpoints.Position, to))` → `(int64, error)` rows touched | `Update` returns rows touched — [update and delete](https://skudra.net/writing/update-and-delete) |
| `ResetCheckpoint` (:93-96) | `Where(ant.Eq(&Checkpoints.Name, n)).Update(ctx, ant.Set(&Checkpoints.Position, 0))` | — |
| `CheckpointsReached` — `name = ANY($1::text[])` (:99-102) | `Where(ant.In(&Checkpoints.Name, names...), ant.Gte(&Checkpoints.Position, min)).Count(ctx)` → `int64` | `ant.In` with an empty list matches nothing, so `n == len(names)` keeps today's `0 == 0` behaviour |
| `CheckpointLag` — correlated subquery (:105-110) | two reads inside one `ant.Isolation(sql.LevelRepeatableRead)` transaction, subtracted in Go — or `ant.SubExpr(db.Events.Where(ant.Not(ant.Like(...))), ant.Max(&Events.Position)).Expr()` with `ant.Col(&Checkpoints.Position).Minus(...)` | `ant.Isolation` is a `TxOption` — [tx.go:375](https://github.com/skudra-go/ant/blob/v0.7.0/tx.go#L375); `SubExpr` — [subqueries](https://skudra.net/queries/subqueries-and-sets) |
| `TryLockSubscriber` — `pg_try_advisory_xact_lock(hashtext(name))` (:112-115) | `db.SubscriberLocks.Where(ant.Eq(&SubscriberLocks.Name, n)).ForUpdate().SkipLocked().First(ctx)`; `ant.ErrNotFound` means busy | `SkipLocked`: [query.go:192-198](https://github.com/skudra-go/ant/blob/v0.7.0/query.go#L192); "When no row is free, `First` returns `ant.ErrNotFound`" — [locks and hints](https://skudra.net/queries/locks-and-hints) |

### 1.2 The two raw strings that already live outside sqlc disappear too

`grep` over `internal/` and `pkg/` (excluding tests) finds exactly two raw SQL strings today, and
neither is in a query file:

- `internal/repo/persistent/projection/postgres.go:105` — `conn.Exec(ctx, "LISTEN events")`. Goes
  with the notifications (§3).
- `internal/repo/persistent/projection/rebuild.go:50-53` — `"TRUNCATE " + strings.Join(tables, ", ")`
  with hand-quoted identifiers (`pgx.Identifier{t}.Sanitize()`), and the comment "TRUNCATE takes no
  parameters". ant has a typed per-table truncate: `db.Posts.Truncate(ctx)` —
  [bulk writes](https://skudra.net/writing/bulk) ("`Truncate` empties a table, faster than `Delete`.
  It fails on a table others still refer to"), verified at
  [upsert.go:1500](https://github.com/skudra-go/ant/blob/v0.7.0/upsert.go#L1500). One call per table
  inside the existing `InTx`, same lock, no string building.

That matters for the "escape hatch" question in a way the raw-vs-ORM framing usually misses: the
repository's *existing* raw SQL outside the query files is the one place with a hand-built statement
and a comment explaining why it cannot be parameterised. The pure-ORM position deletes it.

### 1.3 The hardest query in the repository is not in the event store

`internal/repo/persistent/queries/backfill.sql:18-27` (`MoveLegacyMarkers`) is a data-modifying CTE:
`WITH legacy AS (DELETE … RETURNING substr(name, …)) INSERT … ON CONFLICT DO NOTHING`. ant has no
data-modifying CTE, but it has `DeleteReturning` —
[query.go:1341](https://github.com/skudra-go/ant/blob/v0.7.0/query.go#L1341) — so the statement
becomes `DeleteReturning` (rows of `projection_checkpoints`, with `Name` and `UpdatedAt`),
`strings.TrimPrefix` in Go, and `InsertMany(ctx, markers, ant.WithConflict(ant.OnConflict(&Markers.Domain).DoNothing()))`
in one transaction. The `substr` moves from SQL to Go; the atomicity and the `DO NOTHING` stay. It
runs once at startup (`internal/repo/persistent/eventstore/backfill.go:41-43`).

So the *hardest* statement in the repo — the one most likely to be waved through as "this one needs
raw" — also has a typed form. Which is the point of §4: after this migration there is no statement
left whose shape justifies the hatch.

---

## 2. Why a uniform, typed, checked data layer is worth more here than two preserved mechanisms

### 2.1 The migration deletes the only checker of SQL text

Today, CI's `sqlc-generated` job regenerates from the query files and fails on drift
(`.github/workflows/ci.yml`, `sqlc:` filter at :58-70, job at :162-175). sqlc's analyzer is what
checks that `eventstore.sql` names real columns and real types against the migration schema. The
spec replaces that job with `antvet` plus `migrate check` (spec :124-125, :134).

`antvet` checks field pointers, wrong-model conditions, wrong key types and cross-context saves —
and **explicitly does not look inside raw strings** (<https://skudra.net/tooling/antvet>). So:

- **Pure ORM:** every statement in `internal/` is covered by the compiler *and* by `antvet`, and the
  schema itself is covered by `migrate check` / `drift` against the models. One gate covers
  everything.
- **Hybrid:** the four statements that carry the repository's concurrency and ordering invariants
  are covered by nothing. The checker is deleted in the same change that keeps the unchecked text.

That is not "raw SQL is risky" in the abstract; it is a specific hole in the specific CI job the
spec installs.

### 2.2 The invariant becomes enforceable instead of aspirational

Spec success criterion 2 reads: "No `.sql` query files and no `sqlc.yaml`; no raw SQL strings in
`internal/` or `pkg/`" (spec :199). That is a checkable rule and it can be a CI step:

```
! grep -rnE 'ant\.(Raw|RawFile|FromRaw|SQL|SQLCond)\(' internal/ pkg/
```

With four exemptions the criterion has to be reworded into something like "no raw SQL except the
event store's lock and notify statements", which is not a rule but an allowlist — and allowlists in
a template grow, because the next contributor who finds `ant.SQL` convenient has a precedent and a
grep that says nothing.

### 2.3 A template teaches by what it emits

`tools/gen/templates/domain/internal/repo/persistent/queries/{{.Name.Snake}}.sql.tmpl` emits six
sqlc statements and the repository template
`tools/gen/templates/domain/internal/repo/persistent/{{.Name.Pkg}}/{{.Name.Snake}}.go.tmpl` calls
`queries.New(r.pg.Executor(ctx))` and maps `pgx.ErrNoRows` by hand. Under the spec these become a
model, a probe and an ant repository (spec :121-123), and `scripts/gen-e2e.sh` plus
`tools/gen/templates/templates_test.go` verify the output.

Two idioms in the shipped template means every generated domain, every golden file and every reader
of the template learns that raw SQL is a normal tool here — in a repository whose stated purpose is
"no hand-written SQL files and no code-generation step" (spec :8-9). One idiom means the generator's
output *is* the documentation of how to do this.

### 2.4 Reviewability: typed queries can be inspected without a database

`ToSQL()` returns the statement and arguments with no database, `Explain(ctx)` returns the plan,
`ant.DryRun(ctx, db, fn)` runs real code in a transaction and returns every statement it ran
(<https://skudra.net/tooling/inspecting-queries>). A reviewer of the redesigned append can see the
exact SQL for free. A reviewer of `ant.Raw[any](db, "SELECT pg_advisory_xact_lock($1)")` sees a
string.

The honest counterpoint: ant's compatibility page says "the exact SQL ant writes … can change as
long as it means the same" (<https://skudra.net/reference/compatibility#from-10>), so a typed query
does not pin its statement the way a raw string does. But `migrate check`/`drift` pins the *schema*
the typed query is checked against, which is the part that actually breaks.

### 2.5 Error handling gets better, not worse

Today `internal/repo/persistent/eventstore/eventstore.go:141` classifies the unique violation by
hand:

```go
if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == _uniqueViolation {
```

with `_uniqueViolation = "23505"` at :23 and a `pgx`/`pgconn` import at :10-11. ant classifies it
on every driver: `ant.IsUniqueViolation(err)` —
[errors_kind.go:42](https://github.com/skudra-go/ant/blob/v0.7.0/errors_kind.go#L42) — and
`ant.KindOf(err)` maps `23505` to `KindConflict`. That removes the last `pgconn` type from the
persistence layer, which is exactly what "driver becomes `database/sql`" is supposed to achieve
(spec :27). Keeping raw SQL keeps the pgx-native error handling alive for those paths, which is the
half-migration the spec is trying to avoid.

---

## 3. The redesign preserves the guarantees, and the cost is small and bounded

### 3.1 The append lock: same guarantee, same shape, one fewer statement

`Save` today (`eventstore.go:46-67`): begin tx → `LockEventStore` → `checkVersion` → `applyClaims` →
`append` → `snapshotIfDue` → commit. `Backfill` takes the same lock first
(`backfill.go:63`). The lock is the first statement, it is transaction-scoped, and it is released
by commit, rollback or crash.

`SELECT … FOR UPDATE` on one row of `event_store_lock` has identical properties:

| Property | `pg_advisory_xact_lock` | `FOR UPDATE` on a row |
| --- | --- | --- |
| Scope | transaction | transaction |
| Released by commit / rollback / crash | yes | yes |
| Waiters queue FIFO on the same lock | yes | yes (tuple lock queue) |
| Deadlock detection | yes (heavyweight lock) | yes |
| Respects `lock_timeout` / `statement_timeout` | yes | yes |
| Round trips | 1 statement | 1 statement |
| Waits while the holder is uncommitted | yes | yes (waits on the holder's xid) |

What changes, precisely:

1. **The row must exist.** A missing lock row is `ant.ErrNotFound`, not a block. That is a new
   failure mode and it must be loud (§5, test 3). Seed the row in the migration and refuse to
   append with a message naming the migration if it is absent. Today an advisory lock works on a
   database with no schema at all; that property is not needed — the app applies migrations before
   serving (`internal/app/migrate.go`), and the worker already tolerates a missing schema by
   retrying `EnsureCheckpoint` for a grace period (`runner.go:159-182`).
2. **Never `UPDATE` the lock row.** `SELECT … FOR UPDATE` sets a lock-only `xmax` on the tuple; it
   creates no new row version, so there is no dead-tuple churn to vacuum. An `UPDATE` per append
   would turn that row into a HOT-update hotspot. This is a design rule, not a guess — §5 test 2
   measures `n_tup_upd` on the lock table after a burst.
3. **Lock order is unchanged and single.** One row, always first, so the deadlock surface is the
   same as today: nothing.

And the write path gets *shorter*: `append` currently ends with `q.NotifyEvents(ctx)`
(`eventstore.go:149-151`) — one extra round trip inside every append transaction, plus a
`SELECT pg_notify('events','')` statement to maintain. With polling, that statement is gone. So the
redesign removes a round trip from every append and adds none.

### 3.2 The subscriber lock: `SkipLocked`, not `NoWait` — and this is strictly better

The spec proposes `ForUpdate().NoWait()` (spec :92). **I would not use `NoWait`, for a verified
reason.** ant v0.7.0 has no sentinel for "could not obtain lock"; its own test matches the error
text:

```go
_, err = q.Where(ant.Eq(&Users.ID, alice.ID)).ForUpdate().NoWait().All(ctx)
require.ErrorContains(t, err, "could not obtain lock")   // tests/features/querying/locks_test.go:29-30
```

The only typed handle is `ant.SQLState(err) == "55P03"` — `55P03` is classified
([errors_kind.go:162](https://github.com/skudra-go/ant/blob/v0.7.0/errors_kind.go#L162) maps it to
`KindRetry`), but `KindRetry` also covers `40001` and `40P01`, so it is not a precise "someone holds
this lock" test, and there is no `ant.IsLockUnavailable`. Matching an error string is exactly the
practice the rest of ant's error surface tells you not to follow
("Match errors with `errors.Is`", <https://skudra.net/tooling/errors>).

`SkipLocked` has no such problem, because "the row is locked" and "the row is free" are both typed
outcomes:

```go
_, err := db.SubscriberLocks.Where(ant.Eq(&SubscriberLocks.Name, name)).
    ForUpdate().SkipLocked().First(ctx)

locked := err == nil          // ant.ErrNotFound → another runner holds it
```

ant verifies this behaviour itself (`locks_test.go:33-45`: locked rows are left out, no error), and
the docs state the job-queue shape explicitly ("When no row is free, `First` returns
`ant.ErrNotFound`"). The runner's contract is unchanged: `TryLock` returns `(false, nil)` →
`errBusy` → `report` stays quiet (`runner.go:196-198`, `postgres.go:54-57`).

The one ambiguity `SkipLocked` introduces is that `ErrNotFound` also means *the row does not exist*.
That must not degrade into "silently busy forever", so: create the row at startup with
`Upsert(…DoNothing())`, and on `ErrNotFound` do one plain (non-locking) read of the row; if it is
absent, create it and retry once, otherwise report busy. That is two extra lines and one test, and
it is the difference between a loud failure and a subscriber that quietly never runs.

Two small genuine improvements fall out of a row per subscriber:

- Today's key is `hashtext(name)::bigint` (`eventstore.sql:115`) — a 32-bit hash, so two different
  subscribers can collide and report each other busy. With eight subscribers the probability is
  about 7·10⁻⁸, so this is a footnote, not a bug; but a row per subscriber removes it outright.
- Advisory locks are invisible outside `pg_locks`. A `subscriber_locks` table is queryable: you can
  see the fleet's subscriber set, and you can see a subscriber that has a lock row but no
  `projection_checkpoints` row. Operability is part of a template's job.

### 3.3 Polling: the read load already exists today

This is the load-bearing fact for the whole polling argument, and it is in the repository, not in a
benchmark.

**Every idle subscriber already polls.** `Runner.run` (`runner.go:136-153`) loops
`batch()` → `select { ctx.Done | wake | time.After(pollInterval) }`. When no notification arrives,
the third case fires every `PROJECTION_POLL_INTERVAL`, whose default is **1s**
(`config/cqrs.go:17`). Each `batch()` issues two queries before it can decide it is idle
(`runner.go:227-235`): `Checkpoint(name)` — a primary-key lookup on `projection_checkpoints` — and
`ReadAll(checkpoint, 100)` — `position > $1 … ORDER BY position LIMIT 100`, a primary-key range
scan that returns zero rows when caught up.

Subscribers in this repository: four projectors (`internal/app/task.go:37`, `user.go:38`,
`exchange.go:37`, `passkey.go:39`) plus up to four event handlers
(`user.go:39-44` — welcome email + `CaptureUser`; `task.go:38-40`; `exchange.go:38-40`), where
`capture` returns nothing when analytics is unconfigured (`internal/app/analytics.go:62-68`).
So **5–8 subscribers × 2 queries × 1/s = 10–16 queries/second, today, on an idle system.**

Removing `LISTEN` adds **zero** queries at the default interval. What it changes is only the
idle → busy transition:

- Today: commit → `pg_notify` → the listener goroutine → `notify` chan (cap 1, drops when full,
  `postgres.go:114-118`) → `fanOut` (`runner.go:111-120`) → each subscriber wakes in milliseconds.
- Polling at 1s: mean 500ms, worst case 1s + batch, on the *first* event after an idle period.

**Under load the interval costs nothing.** `batch` returns `full` when it read a full batch, and the
loop `continue`s without waiting (`runner.go:139-141`). A busy store keeps every subscriber in that
mode, exactly as it does today. The poll interval is an idle-wake latency, not a throughput tax.

What polling removes: one dedicated connection outside the pool
(`pkg/postgres/postgres.go:102-111`, `projection/postgres.go:93-107`), ~40 lines of reconnect logic
(`projection/postgres.go:78-118`), and the `pg_notify` round trip in every append. What it adds:
latency on one transition.

**And the fallback path is the one being promoted, not invented.** Today, if the LISTEN connection
drops, the runner logs "projection - listen failed; polling until it reconnects"
(`projection/postgres.go:83`) and the 1s poll carries the system. `Store.Notifications` returning
nil is already a supported mode (`runner.go:98-100`). Polling-only is not a new, untested code
path; it is the existing, exercised fallback with the listener deleted.

### 3.4 The cost that actually matters: `ErrReadModelBehind` is a 503

The app waits for its projections after every write: `behavior.Wait` with
`CQRS_CONSISTENCY_TIMEOUT` (default **2s**) and a **20ms** tick
(`internal/app/buses.go:22`, `config/cqrs.go:12`, `internal/usecase/behavior/behavior.go:173-233`).
On timeout it returns `entity.ErrReadModelBehind`, which is `KindUnavailable`
(`internal/entity/errors.go:86-88`) — i.e. the *command* answers 503 "saved, but not yet readable",
and `behavior.Retry` does **not** retry it (it only retries `ErrConcurrencyConflict`,
`behavior.go:239-255`).

So the poll interval is not a freshness knob; it is on the path to a user-visible error. At the
1s default: 1s wake + batch + per-event transactions (each `move` is `InTx` + `TryLock` + handler +
`AdvanceCheckpoint`, `runner.go:269-296`) + up to 20ms of app tick, against a 2s deadline. That
leaves under a second of slack for a queue of other subscribers' transactions on a pool the operator
sizes (`PG_POOL_MAX` is required and has no default, `config/config.go:58`; the config test uses 2,
`config/config_test.go:17`). **At 1s a meaningful share of successful writes would answer 503.**

The fix is cheap and I would make it part of the design rather than an open question:

- **A head poller at 100ms**, one query per tick, feeding the runner's existing wake channels:
  `ant.MaxOf(ctx, db.Events.Query(), &Events.Position)` — an index-only backward scan on the
  `events` primary key, O(1). Compute it over *all* events (not `WHERE stream_id NOT LIKE '\_%'`,
  which would have to scan past a run of scratch rows) and let `ReadAll`'s filter skip scratch
  streams; a scratch append then wakes eight subscribers for a no-op read, which is harmless.
- **The per-subscriber 1s net stays** as the safety net for error paths, rebuilds and anything the
  head poller cannot see (a rebuild resets a checkpoint without moving the head — but `batch`
  re-reads the checkpoint every cycle, `runner.go:227`, so the 1s net picks it up).

Total: **10 (head) + 10–16 (existing per-subscriber) = 20–26 queries/second**, every one of them a
primary-key lookup or a primary-key range scan returning 0–100 rows. On PostgreSQL 18 with a warm
cache a zero-row index scan is tens to low hundreds of microseconds of server time; 26/s is a few
milliseconds of server CPU per second. In exchange: ≤100ms idle-wake latency (a 10× improvement over
the 1s default, and within the 2s consistency budget with room to spare), one fewer statement per
append, and one fewer long-lived connection.

The trade I am *not* claiming to win: today's notification path wakes subscribers in single-digit
milliseconds. If a deployment needs projection freshness under ~50ms after an idle period, polling
at 100ms is not good enough and `LISTEN` should stay — see §6.

### 3.5 Claims, snapshots and checkpoints

- **Claims** are applied *after* the append lock is taken (`eventstore.go:49` then :57), so they are
  already inside the serialized section. `Upsert(…DoNothing())` + compare-owner is therefore as
  correct as today's conditional `DO UPDATE … WHERE`. The spec's alternative — `FirstOrCreate`,
  whose in-transaction re-read locks the row `FOR UPDATE`
  (<https://skudra.net/transactions#find-or-create-inside-a-transaction>) — adds a *row lock on
  `claims`* that does not exist today. It is harmless (all `Save`s are serialized; `ClaimOwner` is a
  plain read, `eventstore.go:244-255`, and plain reads do not block on row locks), but it is a new
  lock and should be a deliberate choice, not a side effect. I would use `Upsert` + compare.
- **`AdvanceCheckpoint`** keeps its compare-and-set exactly: rows touched == 1
  (`postgres.go:60-66`, `runner.go:286-293`). The `WHERE name AND position = from` predicate is two
  typed conditions.
- **`EnsureCheckpointAtHead`** becomes two statements instead of one. The difference: an append
  landing between the `MaxOf` and the `Upsert` leaves the checkpoint a few milliseconds behind the
  head it would have seen. Both versions are "at some recent head" and both are `DO NOTHING`; a
  `StartsAtHead` subscriber that starts a hair earlier is within its contract
  (`repo.StartsAtHead`, `runner.go:184-190`). Acceptable; note it in the PR.
- **`CheckpointLag`** (`internal/repo/persistent/projection/lag.go:36-47`) becomes two reads. Run
  them in one `db.Tx(ctx, fn, ant.Isolation(sql.LevelRepeatableRead))` so the metric stays a single
  snapshot; it is scraped at `/metrics` cadence, so one extra round trip is noise.

---

## 4. The escape-hatch risk is structural, not hypothetical

### 4.1 What keeps raw SQL from spreading in this repository

Four things, and none of them is "discipline":

1. **`antvet` is blind to it.** The CI gate the spec installs cannot check a raw statement
   (<https://skudra.net/tooling/antvet>). With sqlc gone, a raw statement is the one artefact in the
   persistence layer that no automated check touches.
2. **The success criterion is a grep.** "No raw SQL strings in `internal/` or `pkg/`" (spec :199) is
   enforceable; "no raw SQL except these four" is an allowlist.
3. **The generator never emits it.** `tools/gen` produces CRUD for new domains; the event store is
   hand-written and is not a template output. So the hatch cannot be reached by scaffolding — only
   by a human deciding to open it.
4. **The precedents are already gone.** §1.2: the repository's two existing raw strings
   (`LISTEN events`, the `TRUNCATE` concatenation) are exactly the kind of thing that would be
   grandfathered in under a hybrid policy. Under pure ORM they are deleted, so the codebase contains
   no example of "we allowed ourselves raw SQL once".

### 4.2 What the hybrid's four statements would actually cost

Keep `pg_advisory_xact_lock`, `pg_try_advisory_xact_lock`, `pg_notify` and `LISTEN` as
`ant.Raw`/`ant.UseConn` and the repository has:

- two idioms for the same job, with the more delicate one (locking, wake-up) in the idiom with no
  static checking, no `ToSQL`, no `Explain`, no `DryRun`;
- a native `pgx` connection beside `database/sql` (ant runs on the pgx driver through
  `database/sql`, <https://skudra.net/reference/compatibility#databases>, so pgx stays a
  dependency — but a *second* connection API in the same binary, with its own lifecycle and its own
  error types, is a cost the spec's driver change exists to remove);
- an invariant nobody can check, because the only string-level checker was deleted with sqlc.

### 4.3 The tell: the hatch has no technical justification left

After §1.1–1.3, every statement in `eventstore.sql` and `backfill.sql` has a typed form, including
the data-modifying CTE and the correlated subquery. The remaining arguments for raw SQL are
*preference* ("the statement is clearer as SQL") and *latency* (notifications), not capability. A
preference is not a reason to keep the only unchecked artefact in a template whose point is that the
data layer is typed.

---

## 5. Honest weaknesses of this position

**Things that break or degrade**

1. **Idle-wake latency.** 1s default → some successful writes answer `ErrReadModelBehind` (503) —
   §3.4. This is a real user-visible regression unless the interval is lowered. Mitigation is the
   100ms head poller, at ~10 q/s. If you will not add the head poller, do not ship polling at 1s.
2. **You cannot keep `LISTEN` without a raw statement.** There is no typed `LISTEN`/`NOTIFY` in
   ant. The "keep notifications" option *is* a raw-SQL option. That is the sharpest form of this
   debate: the hybrid side's cheapest concession (keep `pg_notify`) costs the invariant.
3. **The lock rows must exist.** New failure mode: a database whose `event_store_lock` or
   `subscriber_locks` rows were not seeded fails loudly (append) or, if handled carelessly, silently
   (a subscriber that is permanently "busy"). Adopted/baselined databases need a forward migration
   that creates both tables *and* their rows (spec :107-115).
4. **Advisory locks work without a schema; row locks do not.** Any code path that starts before
   migrations are applied changes behaviour. The app applies them at startup
   (`internal/app/migrate.go`); the worker does not (`internal/app/worker.go:23`) and already
   tolerates that (`runner.go:159-182`) — but `TryLock` is called inside `move`, before
   `EnsureCheckpoint` has necessarily succeeded, so the missing-row path must be exercised by a test.
5. **`CheckpointLag` and `EnsureCheckpointAtHead` lose single-statement atomicity** (§3.5). The lag
   metric needs `RepeatableRead` to stay a snapshot; the head checkpoint can start a few
   milliseconds earlier. Both are small and both are fixable.
6. **`ant.Truncate` is one table per call**, not `TRUNCATE a, b, c`. Same transaction, same locks,
   one extra round trip per table during a rebuild. Fine here (read-model tables, rebuild is rare).
7. **Two statements disappear into Go**: `substr(name, 11)` becomes `strings.TrimPrefix`, and lag
   becomes a subtraction. Reviewers who liked reading the SQL lose that; they gain `ToSQL()`.

**Unverified in v0.7.0 (spec :231-237) — I checked what I could**

| Item | Status |
| --- | --- |
| `FirstOrCreate` locking inside a transaction | **Verified in docs**: the re-read locks `FOR UPDATE` and the failed insert runs in a savepoint (<https://skudra.net/transactions>). Signature `(*T, bool, error)` at [upsert.go:1318](https://github.com/skudra-go/ant/blob/v0.7.0/upsert.go#L1318). *Not* verified by running it. |
| `ForUpdate().NoWait()` error surface | **Verified to be weak**: no sentinel; ant's own test matches `"could not obtain lock"`; `55P03` is classified as `KindRetry` only. Avoided entirely by `SkipLocked` + `ant.ErrNotFound`. |
| `SkipLocked` returns `ErrNotFound` for a locked row | **Verified** in ant's v0.7.0 test (`locks_test.go:33-45`) and in the docs. Still needs a test in *this* repo for the row-absent case. |
| Aggregate API (`MaxOf` zero over no rows) | **Verified in docs**; `MaxOf` at [aggregate.go:276](https://github.com/skudra-go/ant/blob/v0.7.0/aggregate.go#L276). Not run against this schema. |
| `uuid.UUID` as a non-generated key | Not verified. Note `ant.ErrZeroKey` (new in v0.5) fires on a zero string/UUID key, so `NotGenerated` UUID keys must be filled in Go — the repository already does (`google/uuid` in the read models). |
| `antvet` on a field pointer from the wrong model | **Verified in docs**; not run here. |
| `ant.Isolation` on a `Tx` | **Verified in source** ([tx.go:375](https://github.com/skudra-go/ant/blob/v0.7.0/tx.go#L375)); `ErrNestedIsolation` if nested. |

**The pre-1.0 risk is real and it applies to the pure path more than the hybrid one.** v0.7.0 was
released 2026-12-11; the hosted docs still describe v0.6.0 as latest and link their "tested in"
paths to the v0.6.0 tree; pkg.go.dev marks the module not stable. A typed rewrite touches every
repository, so a breaking release costs more than four raw strings would. The mitigation is the
pin (spec :190, :213) plus ant's stated API-stability contract
(<https://skudra.net/reference/compatibility#from-10>: every exported name, the behaviour the docs
and `tests/features` describe, the migration file format and history table) — not the hybrid.

**What would make me switch to raw SQL** (falsifiable, checked in this order)

1. If the concurrency test shows the single lock row behaves materially worse than an advisory lock
   under real contention — lock-queue starvation, or measurable bloat in `pg_stat_user_tables` on
   `event_store_lock` despite never updating it. Then: `ant.UseConn` + `ant.Raw` for
   `pg_advisory_xact_lock` only, and keep everything else typed.
2. If `SkipLocked` + `ErrNotFound` cannot distinguish "locked" from "absent" without a second
   blocking read. (I believe it can; test 5 proves it.)
3. If a deployment requires projection wake-up under ~50ms after idle. Then `LISTEN` stays, with
   the explicit concession that one raw statement exists and the grep gate has one documented
   exemption.
4. If ant's `Truncate` fails on a read-model table with foreign keys where today's raw `TRUNCATE`
   does not. (Both refuse without `CASCADE`; `rebuild.go:50-53` does not use `CASCADE` either, so
   this should be a no-op — but check it.)
5. If a future ant release breaks the typed API faster than the repository can absorb it. The
   fallback is a thin internal wrapper package, not raw SQL.

---

## 6. Tests that would prove the redesign, and what only production will show

### 6.1 Tests to write (all against real PostgreSQL — ant has no fake, and SQLite has no `FOR UPDATE`)

Concurrency tests need a database of their own: `anttest.Isolate` binds a test to one connection and
must not be shared between goroutines (<https://skudra.net/testing>). The spec already says this
(spec :182-184).

| # | Test | What it proves |
| --- | --- | --- |
| 1 | `TestAWriteCommittedLateIsStillReadInOrder` (rewrite of `integration-test/eventstore_test.go:140-196`) | The ordering guarantee holds with the row lock. The instrument must change: `waitingForAnAdvisoryLock` (:127-134) queries `pg_locks` for `locktype='advisory'`; with a row lock the waiter waits on the holder's xid/tuple — use `pg_locks WHERE NOT granted AND locktype IN ('tuple','transactionid')`. **Keep the assertion** (`slowPos < fastPos` and both seen by the tailer); change only the instrument. |
| 2 | `TestTheAppendLockRowIsNeverUpdated` | After 1,000 parallel appends on separate connections: `count(*) = 1` in `event_store_lock` and `n_tup_upd = 0` in `pg_stat_user_tables`. Proves `FOR UPDATE` is lock-only and the design rule in §3.1 is respected. |
| 3 | `TestAMissingAppendLockRowFailsLoudly` | Delete the lock row; `Save` returns an error naming the migration, and nothing is written. Proves the new failure mode is loud, not a hang and not a silent partial append. |
| 4 | `TestTwoRunnersHandleASubscriberOneAtATime` | Two runners on separate pools, N events; each position handled exactly once and `TryLock` returns `(false, nil)` while held. Extends `integration-test/projection_test.go:136-182` from one runner to two. |
| 5 | `TestTryLockDistinguishesBusyFromAbsent` | Hold the `subscriber_locks` row in connection A → `TryLock` on B is `(false, nil)`. Delete the row → `TryLock` must not report busy-forever: it creates the row and retries, or returns a distinct error. This is the test that keeps §3.2's ambiguity honest. |
| 6 | `TestEverySubscriberWakesWithinThePollInterval` | With `pollInterval = 100ms` and `Notifications` returning nil, an appended event is handled within interval + batch. With `pollInterval = 1h`, it is not handled at all. This replaces the deleted claim in `integration-test/projection_test.go:106-107` ("An hour between polls: only the LISTEN notification can wake the runner in time") — the *assertions* of that test (delivered once, resumed after restart, replayed after rebuild) survive; its mechanism assumption must be rewritten, and this test supplies the new evidence. |
| 7 | `TestAWriteWhoseProjectionIsLateAnswersReadModelBehind` | With a 1h poll interval, a command commits its events and then returns `entity.ErrReadModelBehind` after 2s (`behavior.go:229-230`), and the event is still stored. Makes the interval ↔ 503 coupling (§3.4) a tested fact, so the default is a deliberate choice (spec success criterion 6). |
| 8 | `TestAdvanceCheckpointMovesOnlyFromTheReadPosition` | Database-backed version of the compare-and-set: reset the checkpoint between the read and the advance → rows touched 0 → `errMoved` (`runner.go:286-293`). |
| 9 | `TestATakenClaimIsRejected` | Two owners claim the same value in two transactions; exactly one wins, the loser gets `eventcodec.ClaimTaken` (`eventstore.go:106-108`). Proves `Upsert(…DoNothing())` + compare is equivalent to the conditional `DO UPDATE … WHERE`. |
| 10 | `TestCheckpointLagMatchesOneSnapshot` | On a fixed fixture, compare the two-read lag (in a `RepeatableRead` tx) with the old correlated-subquery result. Proves the metric did not silently change meaning. |
| 11 | `TestRebuildEmptiesEveryTableAndReplays` | `db.<Table>.Truncate(ctx)` per table inside `InTx` empties them, the checkpoint is 0, and the running runner replays every event. Covers the replacement for `rebuild.go:50-53`. |
| 12 | `TestSaveJoinsTheTransactionTheContextCarries` (already exists, `eventstore_test.go:60-75`) | Guards the `db.Tx` + `ant.InTx` binding: a repository holding `db` and given an unbound `ctx` writes *outside* the transaction and waits on its locks (<https://skudra.net/transactions#code-that-holds-db>). Keep it, and add the same shape for a projector write. |

### 6.2 CI gates that replace the sqlc job

- `go vet ./...` + `go tool antvet ./...` — the typed-layer check.
- `go run ./cmd/migrate check` and `drift` on a fresh database — the schema check.
- **The grep gate** (§2.2) — the invariant check. This is the one that keeps the hatch from growing;
  without it, "no raw SQL" is a convention.
- The existing integration suite, unchanged in behaviour (spec :177-180).

### 6.3 What only production will show

- **Lock-queue behaviour on a hot row.** PostgreSQL's tuple-lock queue is FIFO, but advisory locks
  and tuple locks are different lock managers with different contention profiles. Throughput under
  real write concurrency (say 50 concurrent commands) is unmeasurable in CI. Watch
  `pg_stat_activity.wait_event_type='Lock'` and the p99 of `Save`.
- **Bloat of the single lock row over months.** `SELECT … FOR UPDATE` is lock-only, so no dead
  tuples — but that is a claim about PostgreSQL internals that only a long-running table's
  `pg_stat_user_tables` confirms.
- **The real latency distribution of the poll loop, and how often 503s appear.** No test knows the
  production event rate, the pool size (`PG_POOL_MAX` is operator-set, `config/config.go:58`) or the
  subscriber count. This is why §3.4 recommends 100ms and why `projection_lag_events`
  (`projection/lag.go`) should get an alert rather than staying informational.
- **Plan stability of `MAX(position)`** if `events` is ever partitioned or the primary-key index
  bloats; and of `ReadAll`'s `position > $1 … ORDER BY position LIMIT 100` under a long run of
  scratch rows.
- **A pooler in transaction mode.** Both an advisory *transaction* lock and a row lock live in the
  transaction, so both are safe; but ant's *migrator* uses a session advisory lock, which does not
  survive a transaction-mode pooler (<https://skudra.net/migrations/deploying>). If anyone later
  reintroduces an advisory lock via `ant.UseConn`, session-vs-transaction becomes a production-only
  bug.
- **Loss of a self-healing property.** Today, if the polling path were broken (say `ReadAll`
  returned nothing), `LISTEN` would still wake the runner and the bug would surface as a missed
  event. Polling-only has no such cross-check: a mis-wired interval looks like a slow system. The
  compensation is the lag metric plus an alert, and test 6 (1h interval ⇒ nothing handled).

---

## 7. Summary

- Every statement in `eventstore.sql` (19) and `backfill.sql` (4) has a verified typed ant form,
  including the data-modifying CTE (`DeleteReturning` + `InsertMany`) and the correlated subquery
  (`MaxOf` + `RepeatableRead`). The repository's two raw strings outside sqlc — `LISTEN events` and
  the hand-built `TRUNCATE` — disappear too.
- The append lock is equivalent in scope, lifetime, queueing, deadlock detection and round trips,
  and the write path gets one statement *shorter* because `pg_notify` goes. The subscriber lock is
  better as `SkipLocked` + `ant.ErrNotFound` than as `NoWait`, which in v0.7.0 has no sentinel and
  whose own test matches error text.
- Polling adds **zero** read load at the default interval — every subscriber already polls twice a
  second — and costs latency only on the idle → busy transition. The cost that matters is the 2s
  `ErrReadModelBehind` budget, which makes a 1s default unsafe; a 100ms head poller
  (`MAX(position)`, index-only) fixes it for ~10 queries/second.
- The hybrid keeps the repository's most delicate statements in the one artefact that the new CI
  gate cannot check, in a template whose generator teaches one idiom and whose spec says "no raw SQL
  strings in `internal/` or `pkg/`". There is no statement left whose shape requires the hatch.

**Sources.** Repository: `tasks/orm-migration-spec.md`; `internal/repo/persistent/queries/eventstore.sql`,
`backfill.sql`; `internal/repo/persistent/eventstore/{eventstore,reader,backfill}.go`;
`internal/repo/persistent/projection/{postgres,runner,rebuild,checkpoints,lag,subscribers}.go`;
`pkg/postgres/{postgres,tx}.go`; `internal/app/{buses,worker,modules,user,task,exchange,passkey,analytics}.go`;
`config/{cqrs,config}.go`; `internal/usecase/behavior/behavior.go`; `internal/entity/errors.go`;
`integration-test/{eventstore,projection}_test.go`; `.github/workflows/ci.yml`; `Makefile`;
`tools/gen/templates/domain/...`. ant v0.7.0 source:
[query.go](https://github.com/skudra-go/ant/blob/v0.7.0/query.go),
[errors_kind.go](https://github.com/skudra-go/ant/blob/v0.7.0/errors_kind.go),
[tx.go](https://github.com/skudra-go/ant/blob/v0.7.0/tx.go),
[upsert.go](https://github.com/skudra-go/ant/blob/v0.7.0/upsert.go),
[aggregate.go](https://github.com/skudra-go/ant/blob/v0.7.0/aggregate.go),
[raw.go](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go),
[tests/features/querying/locks_test.go](https://github.com/skudra-go/ant/blob/v0.7.0/tests/features/querying/locks_test.go).
Docs: <https://skudra.net/llms.txt>, <https://skudra.net/llms-full.txt>, and the pages cited inline
(locks and hints, raw SQL, upsert and merge, aggregates, subqueries, composing, errors, antvet,
transactions, connections, bulk writes, testing, inspecting queries, compatibility).
