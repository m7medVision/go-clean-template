# Debate: keep raw SQL for the PostgreSQL-specific event-store statements

**Position:** raw SQL for the few PostgreSQL-specific statements, ant for everything else.

**Verified against:** ant v0.7.0 source at the tag (`raw.go`, `ant.go`, `errors_kind.go`), the hosted
docs, and this repository's checked-in code and tests. Read on 2026-12-11.

---

## 0. Thesis in one paragraph

The event store's coordination statements are not queries; they are calls into three PostgreSQL
primitives — `pg_advisory_xact_lock`, `pg_try_advisory_xact_lock`, `pg_notify`/`LISTEN` — that ant
does not model and that ant's own documentation demonstrates *with raw SQL*
([connections.md](https://skudra.net/transactions/connections), showing
`ant.Raw[any](bound, "SELECT pg_advisory_lock(42)").Exec(ctx)`). Replacing them with row locks and
polling does not make them safer; it converts three zero-DDL coordination primitives into two new
tables, two new failure modes, and a rewritten test suite — and the spec's own boundaries forbid the
table changes it requires (§2.1). ant's raw escape hatch is a documented, first-class API with bound
arguments and `FailedSQL` error reporting, and keeping it costs three statements' worth of static
checking that ant's ORM path does not have either, because `antvet` cannot see inside `ant.Raw` and
cannot see the database schema (§4). The pure-ORM path is more code, more DDL, more untested
concurrency, and has weaker evidence. The raw path is a three-line diff whose correctness is guarded
by a test that already exists and passes today (§5).

---

## 1. The concrete split

### 1.1 Stays raw — three statements, plus the listener

| # | Statement | Call sites today | ant form |
|---|---|---|---|
| 1 | `SELECT pg_advisory_xact_lock($1)` | [`eventstore.go:49-51`](../../internal/repo/persistent/eventstore/eventstore.go#L49), [`backfill.go:60-62`](../../internal/repo/persistent/eventstore/backfill.go#L60) | `ant.Raw[any](tx, "SELECT pg_advisory_xact_lock(?)", _lockKey).Exec(ctx)` |
| 2 | `SELECT pg_try_advisory_xact_lock(hashtext($1)::bigint)` | [`projection/postgres.go:55-57`](../../internal/repo/persistent/projection/postgres.go#L55) | `ant.Raw[bool](tx, "SELECT pg_try_advisory_xact_lock(hashtext(?)::bigint)", name).First(ctx)` |
| 3 | `SELECT pg_notify('events', '')` | [`eventstore.go:149-151`](../../internal/repo/persistent/eventstore/eventstore.go#L149), [`rebuild.go:63-65`](../../internal/repo/persistent/projection/rebuild.go#L63) | `ant.Raw[any](tx, "SELECT pg_notify('events', '')").Exec(ctx)` |
| 4 | `LISTEN events` + `WaitForNotification` | [`projection/postgres.go:105-118`](../../internal/repo/persistent/projection/postgres.go#L105) | unchanged: native `*pgx.Conn` via [`postgres.go:104-111`](../../pkg/postgres/postgres.go#L104) |

`ant.Raw` accepts a `Handle`, defined in
[`ant.go`](https://github.com/skudra-go/ant/blob/v0.7.0/ant.go) as `type Handle interface { context() *Context }`
— "any value that embeds Context, such as a `*AppDB`". The `tx *AppDB` that `db.Tx` passes to its
callback is built by `bindState`, so it satisfies `Handle` and its `state.exec` is the transaction's
executor. That is what makes statement 1 and 2 correct: an `*_xact_*` advisory lock taken on the
transaction's own connection is released exactly at `COMMIT`/`ROLLBACK`, which is the guarantee
[`eventstore.sql:1-3`](../../internal/repo/persistent/queries/eventstore.sql#L1) documents.

Three facts make these three statements the right raw set rather than a larger or smaller one:

- **None of them reads or writes a model table.** Statements 1 and 3 return `void`; statement 2
  returns a boolean. There is no row to track, no tenant filter to apply, no column mapping to get
  wrong — the exact things ant's ORM layer exists to provide.
- **All three are constant text with bound arguments.** `dialect.Bind` rewrites `?` to `$1`
  ([`raw.go` `prepare`](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go)). There is no dynamic
  SQL and therefore no injection surface to manage.
- **Each is exercised by an existing integration test on every CI run.** See §5.

### 1.2 Moves to ant — the other 14 statements in `eventstore.sql`

These are ordinary model queries and ant expresses them directly, with better ergonomics than
`queries.XxxParams` structs and no sqlc regeneration step:

| Statement ([`eventstore.sql`](../../internal/repo/persistent/queries/eventstore.sql)) | ant |
|---|---|
| `StreamVersion` (:7-10) | `ant.MaxOf` over `Events.StreamVersion` — "`SumOf` over no rows returns the zero value", so `COALESCE(MAX(...),0)` is the default, not extra code |
| `AppendEvent` (:12-15) | `db.Events.Insert(ctx, &Event{...})`, `Position` a DB-generated key read back |
| `ReadStream` (:17-21) | `Where(Eq(StreamID), Gt(StreamVersion, after)).OrderBy(&Events.StreamVersion)` |
| `ReadAll` (:23-32) | `Where(Gt(Position, after), Not(Like(&Events.StreamID, `\_%`))).OrderBy(&Events.Position).Limit(n)` |
| `GetSnapshot` (:38-41) | `Find` / `Single` |
| `PutSnapshot` (:43-50) | `Upsert(ctx, snap, ant.OnConflict(&Snapshots.StreamID))` |
| `ReleaseClaim` (:61-63) | `Where(And(Eq(Scope), Eq(Value), Eq(OwnerID))).Delete(ctx)` |
| `ClaimOwner` (:65-68) | `Where(And(Eq(Scope), Eq(Value))).Single(ctx)` |
| `EnsureCheckpoint` (:70-73) | `Upsert(ctx, cp, ant.OnConflict(&Checkpoints.Name).DoNothing())` |
| `GetCheckpoint` (:81-84) | `Find` / `Single` |
| `AdvanceCheckpoint` (:86-91) | `Where(And(Eq(Name), Eq(Position, from))).Update(ctx, ant.Set(&C.Position, to), ant.Set(&C.UpdatedAt, now))` — rows touched is the CAS |
| `ResetCheckpoint` (:93-96) | `Where(Eq(Name)).Update(ctx, ant.Set(&C.Position, 0))` |
| `CheckpointsReached` (:98-102) | `Where(And(ant.In(&C.Name, names...), Gte(&C.Position, min))).Count(ctx)` |
| `CheckpointLag` (:104-110) | two queries composed in Go, or a subquery ([subqueries-and-sets](https://skudra.net/queries/subqueries-and-sets)) |

The spec's mapping for these ([spec:100-102](../../tasks/orm-migration-spec.md#L100)) is sound. I have
no disagreement there.

### 1.3 Two statements where the pure-ORM redesign is a genuine behaviour change

**`InsertClaim` ([`eventstore.sql:52-59`](../../internal/repo/persistent/queries/eventstore.sql#L52)) cannot be expressed in ant's `Upsert`, and this is verifiable.**

The SQL is `ON CONFLICT (scope, value) DO UPDATE SET owner_id = claims.owner_id WHERE
claims.owner_id = EXCLUDED.owner_id` — a conflict `WHERE` predicate on the existing row, whose
0-versus-1 row count *is* the claim decision ([`eventstore.go:101-108`](../../internal/repo/persistent/eventstore/eventstore.go#L101)).
ant's conflict API is `OnConflict(&col).And(...)` plus `.DoNothing()`, `.DoUpdate(fields)` or
`.Set(...)` ([upsert-and-merge](https://skudra.net/writing/upsert-and-merge)). The only `WHERE` ant
writes on the update branch is a `version` check (`WHERE "docs"."version" = $6`), not a general
predicate. `.Set(...)` can assign from the existing row but cannot add the `WHERE`. So:

- `.Set(...)` without a `WHERE` always updates → always 1 row → the claim decision is destroyed.
- `.DoNothing()` reports `false` for *both* "someone else owns it" and "I already own it" → the
  idempotent re-claim case becomes indistinguishable from the taken case.

The spec concedes this and proposes `FirstOrCreate` + owner comparison ([spec:94](../../tasks/orm-migration-spec.md#L94)),
while listing `FirstOrCreate`'s locking behaviour as unverified ([spec:233](../../tasks/orm-migration-spec.md#L233)).
That is a rewrite of a correctness-critical idempotency primitive into 1–3 round trips plus a
savepoint, on the strength of an open question. The raw statement is one line that has been running
in production. **`InsertClaim` should stay raw**, or at minimum be the first thing proven, not the
last.

**`EnsureCheckpointAtHead` ([`eventstore.sql:75-79`](../../internal/repo/persistent/queries/eventstore.sql#L75))** is `INSERT … SELECT $1, COALESCE(MAX(position),0) FROM events ON CONFLICT DO NOTHING`. ant's `Upsert` inserts *a struct*, not a `SELECT`; `InsertFrom` takes `ant.WithConflict` and can do `INSERT … SELECT … ON CONFLICT … DO NOTHING` in one statement ([bulk.md](https://skudra.net/writing/bulk)). So there is a plausible one-statement ant form via `ant.Project` + `ant.IntoExpr(…, ant.MaxOf(&Events.Position))`. If that works, ant wins here and the round-trip cost is zero. If it does not, this is a fourth raw statement. **This one is worth a spike, not a commitment.**

**`TRUNCATE` ([`rebuild.go:41-55`](../../internal/repo/persistent/projection/rebuild.go#L41))** is a
third contested case. ant's `Truncate` is per-table
([bulk.md](https://skudra.net/writing/bulk): `db.Posts.Truncate(ctx)`); the code builds one
comma-joined `TRUNCATE a, b, c` deliberately. Inside one transaction the locking is equivalent
(`ACCESS EXCLUSIVE` held to commit either way), but the *acquisition order* differs: one statement
takes all locks at once and cannot deadlock with a concurrent `Rebuild` over an overlapping table
set, while N sequential `Truncate` calls acquire them one at a time and can. `Rebuild` is
operator-initiated and therefore exactly the situation where two runs overlap. Keep this raw.

**Net:** 3 to 5 raw statements out of 17 in `eventstore.sql`, plus one `LISTEN` on a native pgx
connection that is already outside sqlc today.

---

## 2. What is preserved verbatim, and what the pure-ORM redesign changes

### 2.1 The append commit-order guarantee

**Raw:** byte-identical statement, byte-identical semantics. `pg_advisory_xact_lock` is taken as the
first statement of the append transaction ([`eventstore.go:49`](../../internal/repo/persistent/eventstore/eventstore.go#L49))
and released at commit. The invariant — *positions commit in the order they are assigned, so a
reader that has passed a position never sees an earlier one commit later*
([`eventstore.sql:1-3`](../../internal/repo/persistent/queries/eventstore.sql#L1)) — is unchanged by
construction.

**Pure ORM:** same invariant, new mechanism, and **two new tables that the spec's own boundary
forbids.** [spec:215-216](../../tasks/orm-migration-spec.md#L215) picks `ForUpdate()` on a single-row
`event_store_lock`; [spec:92](../../tasks/orm-migration-spec.md#L92) adds `subscriber_locks`. But
[spec:191](../../tasks/orm-migration-spec.md#L191) says: *"**Ask first:** any change to table shape
beyond what the adopted baseline already has."* The adopted baseline is
[`00001_baseline.sql`](../../internal/app/migrations/00001_baseline.sql) — eleven tables, none of
them `event_store_lock` or `subscriber_locks`. The redesign requires exactly what the boundary
forbids.

It also introduces a **hard bootstrap dependency with no migration-time signal.** `pg_advisory_xact_lock`
needs no DDL, no row, and no migration: the bigint keyspace is empty by construction and works on any
PostgreSQL database. `ForUpdate()` on a single-row table needs the table *and* the row to exist.
[spec:109-112](../../tasks/orm-migration-spec.md#L109) adopts `pg_dump --schema-only` as the baseline,
which cannot contain a row that does not exist in the source database. On any already-deployed
database, the first append after cutover runs `Single(ctx)` against an empty table, gets
`ant.ErrNotFound`, and **every `Save` fails** — a total write outage, discovered at the first
request, not at `migrate up` and not by `drift`. The advisory lock has no equivalent failure mode.

A second, smaller asymmetry: `_lockKey = 0x6576656e7473` ([`eventstore.go:21`](../../internal/repo/persistent/eventstore/eventstore.go#L21))
is ~1.8e15, while `hashtext(name)::bigint` is within ±2^31, so the two advisory keyspaces are
provably disjoint. With row locks the disjointness is structural. No change in safety, but the
current design was clearly thought about and the redesign should be held to the same standard.

### 2.2 The subscriber try-lock

**Raw:** `pg_try_advisory_xact_lock` returns `true`/`false` directly.
[`runner.go:271-278`](../../internal/repo/persistent/projection/runner.go#L271) maps `false` to
`errBusy`, which [`report` swallows as "no failure"](../../internal/repo/persistent/projection/runner.go#L196)
so a busy subscriber is not a GlitchTip issue. Clean.

**Pure ORM:** `ForUpdate().NoWait()` emits `FOR UPDATE NOWAIT`
([locks-and-hints](https://skudra.net/queries/locks-and-hints)). PostgreSQL raises **`55P03`
`lock_not_available`** — an error, not a `false`. ant classifies it as
`KindRetry` ([`errors_kind.go`](https://github.com/skudra-go/ant/blob/v0.7.0/errors_kind.go):
`case state == "40001", state == "40P01", state == "55P03": return KindRetry`), with no sentinel to
`errors.Is` against. [spec:237](../../tasks/orm-migration-spec.md#L237) lists this as an open
question; here is the answer, and it means `Store.TryLock` must be written as SQLSTATE sniffing:

```go
err := db.SubscriberLocks.Where(ant.Eq(&SL.Name, name)).ForUpdate().NoWait().Single(ctx)
switch {
case errors.Is(err, ant.ErrNotFound): return ???, nil   // <-- the trap
case ant.SQLState(err) == "55P03":    return false, nil
case err != nil:                      return false, err
default:                              return true, nil
}
```

The `ErrNotFound` branch is a **new silent failure mode.** A subscriber whose `subscriber_locks` row
is missing (a projector added after startup; a row deleted by an operator) returns `false`, which
`move` turns into `errBusy`, which `report` suppresses without logging. The subscriber parks
indefinitely with no log line and no metric. With `pg_try_advisory_xact_lock` there is no row to be
missing and the answer is always a clean boolean. The spec also does not say where the
`Upsert(...).DoNothing()` row creation lives ([spec:92](../../tasks/orm-migration-spec.md#L92) says
"at startup", but the natural place is [`ensureCheckpoint`](../../internal/repo/persistent/projection/runner.go#L159),
which the spec leaves alone).

### 2.3 Commit-time wake-up

**Raw:** `pg_notify` inside the append transaction is delivered by PostgreSQL at `COMMIT`
([`eventstore.sql:34`](../../internal/repo/persistent/queries/eventstore.sql#L34)), so a rolled-back
append — including the unique-violation path at
[`eventstore.go:141-143`](../../internal/repo/persistent/eventstore/eventstore.go#L141) — notifies
nobody. The signal is causally tied to the commit. Unchanged.

**Pure ORM:** polling. Correct (the `AdvanceCheckpoint` compare-and-set at
[`runner.go:286-293`](../../internal/repo/persistent/projection/runner.go#L286) already makes a
spurious wake harmless), but strictly weaker: a wake means "something may be there" rather than "this
commit happened". The mechanism that guarantees exactly-once is unchanged either way; what is lost is
the signal, not the safety.

**The case the spec does not mention: `Rebuild`.**
[`rebuild.go:63-65`](../../internal/repo/persistent/projection/rebuild.go#L63) calls `NotifyEvents`
inside the `TRUNCATE` + `ResetCheckpoint` transaction. That notification is the *only* thing that
tells an already-running runner its checkpoint moved backwards. With polling, a rebuild's replay
starts up to `pollInterval` late — on an operator-initiated action they are watching. This is the
single highest-value notification in the system and the one most expensive to lose.

---

## 3. Operational consequences

### 3.1 Latency and load — where my side is weakest, stated plainly

`PROJECTION_POLL_INTERVAL` defaults to `1s`
([`config/cqrs.go:17`](../../config/cqrs.go#L17), [`.env.example:71`](../../.env.example#L71)), and
[`runner.go:148-152`](../../internal/repo/persistent/projection/runner.go#L148) already waits on
`wake` **or** `pollInterval`. So the fallback poll already runs at 1s today. **Removing `pg_notify`
does not reduce steady-state read load at the default interval, and does not materially worsen
append-to-projection latency.** Anyone arguing otherwise is arguing against the config file.

The real costs are three, and none of them is latency:

1. **A degree of freedom is removed.** Today `PROJECTION_POLL_INTERVAL` is a *fallback* that can be
   raised freely, because notifications carry the signal — the integration test raises it to
   `time.Hour` ([`projection_test.go:106-107`](../../integration-test/projection_test.go#L106))
   precisely to prove the notification works. Once polling is the only signal, the interval becomes
   load-bearing: it is a permanent latency-versus-load dial you can no longer turn down. That is an
   operational regression independent of its current value.
2. **Load goes up, not down.** [spec:221](../../tasks/orm-migration-spec.md#L221) adds "a
   head-position poller feeding the runner's existing wake channel" *and* keeps "the per-subscriber
   `pollInterval` … as a safety net". That is one global poller plus every per-subscriber poll, where
   today the per-subscriber poll is the only fallback. The pure-ORM design adds a query stream.
3. **The degradation ladder disappears.** [`listen`](../../internal/repo/persistent/projection/postgres.go#L78)
   already handles a dropped listener by logging
   `"projection - listen failed; polling until it reconnects"` and degrading to polling. That is a
   working, tested, *observable* degradation path. After the redesign there is no "notification path
   is down" state to distinguish from "no events arrived" — the most useful projection alert an
   operator has today is deleted.

### 3.2 Recovery and observability

- **Advisory locks release on crash with no cleanup**, because they are transaction-scoped. The
  row-lock design preserves this ([spec:218-220](../../tasks/orm-migration-spec.md#L218) reasons
  correctly), *provided* the rows exist. That proviso is the whole problem (§2.1, §2.2).
- **`ant.FailedSQL(err)`** returns the statement behind an error with placeholders and no values
  ([`errors_kind.go`](https://github.com/skudra-go/ant/blob/v0.7.0/errors_kind.go)), so a failing raw
  statement is as debuggable as a failing ORM statement. The observability gap for raw SQL is
  smaller than it first appears.
- **`ant.Raw` results are not tracked and global filters do not reach it** ([raw-sql](https://skudra.net/queries/raw-sql)).
  Irrelevant for three void/boolean statements against no model table, but it must be stated: this
  is a real property of the escape hatch, not a non-issue.

### 3.3 The projection runner, today versus after

**Today:** `PostgresStore.Notifications` returns a channel; `Runner.Run` fans it out to every
subscriber's wake channel ([`runner.go:98-100`](../../internal/repo/persistent/projection/runner.go#L98));
each subscriber loop waits on `wake` or `pollInterval` ([`runner.go:148-152`](../../internal/repo/persistent/projection/runner.go#L148)).
`rebuild` notifies in its transaction so the running runner replays.

**After (raw):** *identical.* `runner.go` and `rebuild.go` need no redesign at all. This matches
[spec:103-104](../../tasks/orm-migration-spec.md#L103)'s claim that the `Store` interface is
unchanged — and with the raw path the claim is free rather than aspirational.

**After (pure ORM):** `Notifications` returns nil ([spec:93](../../tasks/orm-migration-spec.md#L93)),
which `runner.go:98` already supports — but the wake channel is then fed by a new head poller that
does not exist, and `rebuild.go:63` must be rewritten to drop its `NotifyEvents`, and the integration
test at [`projection_test.go:106-107`](../../integration-test/projection_test.go#L106) must be
rewritten because its `time.Hour` poll is load-bearing. Four files touched to remove a mechanism
that worked.

---

## 4. The costs of raw SQL, honestly

**No compile-time checking.** True, and the most serious cost. But the honest framing is that the
comparison is *not* "raw = unchecked, ORM = checked". sqlc currently provides schema-aware analysis
of all 54 queries; ant does not provide it for any of them. ant's own docs say a pointer from
another model's probe "compiles, then errors at runtime or is reported by `antvet`"
([tradeoffs.md:13](tradeoffs.md#L13), [field-probes](https://skudra.net/models/field-probes)).
`antvet`'s four checks are: non-probe pointer, wrong-model pointer, wrong `Find` key type, and
save-through-a-context-that-did-not-load-it
([antvet](https://skudra.net/tooling/antvet)). None of them checks that a column exists in the
database. So dropping sqlc already costs the schema check for every query; keeping three raw
statements adds three more uncovered ones, not a new class of uncovered thing. The marginal cost is
3 of 17, not 3 of 3.

**No `antvet` coverage, explicitly.** `antvet` documents: *"It does not look inside strings passed
to `ant.Raw`, `ant.SQL` and the like."* ([antvet](https://skudra.net/tooling/antvet)). So `antvet`
will never see these statements. The mitigation is that each one is a 40-character constant string
covered by a real integration test, which is stronger evidence than `antvet` would have been.

**No tracking, no global filters, no `ToSQL`/`DryRun` inspection.** Documented above; immaterial for
these three. `ant.SQL`/`SQLCond` exist for fragments when a typed query needs a raw piece
([expressions](https://skudra.net/queries/expressions)), with arity checking on the `?` marks.

**String-SQL maintenance and injection discipline.** The rule is one line: *never build the text.*
The repo already has the counterexample to avoid —
[`rebuild.go:52`](../../internal/repo/persistent/projection/rebuild.go#L52) builds
`"TRUNCATE " + strings.Join(tables, ", ")` from `pgx.Identifier{}.Sanitize()` over a code-defined
list. It is safe (the names come from `Projector.Tables()`, not from input) and its comment says so,
but it is the pattern a reviewer must watch for. If the team wants the statements out of Go source,
`ant.RawFile` reads from a `go:embed` `fs.FS` ([`raw.go`](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go)).
A single file, one doc comment per statement, a `// NEVER format values into these strings` header.

**Two unverified implementation details, which are exactly the cost of raw SQL.** (a) Whether pgx
stdlib's `ExecContext` accepts `SELECT pg_advisory_xact_lock($1)` (expected yes; pgx's `Exec`
discards rows), or whether `.First(ctx)` with a cast is needed. (b) Whether `ant.Raw` on the `tx`
handle from `db.Tx` routes to the transaction's executor rather than the pool — structurally it does
(`Handle.context().state.exec`), but **if it did not, the append lock would be taken on another
connection and released at the end of that statement's implicit transaction, silently destroying
commit ordering.** That is the one catastrophic failure mode of the raw path, and it is precisely
what `TestAWriteCommittedLateIsStillReadInOrder` exists to catch (§5). That is not a coincidence;
it is the argument for the raw path's evidence base.

---

## 5. Migration risk: which choice ships without a subtle concurrency bug

The strongest evidence in this debate is that **the repository already contains tests that are
written against the raw mechanisms, and they pass.**

**`TestAWriteCommittedLateIsStillReadInOrder`**
([`integration-test/eventstore_test.go:140-197`](../../integration-test/eventstore_test.go#L140))
is the append-order proof. Its synchronization primitive is
[`waitingForAnAdvisoryLock`](../../integration-test/eventstore_test.go#L127), which queries
`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted)`
([`:130-131`](../../integration-test/eventstore_test.go#L130)). The test waits until the second
writer has *either* committed *or* is visibly blocked on the advisory lock, then reads
([`:177-186`](../../integration-test/eventstore_test.go#L177)). Under a row-lock design that
predicate is `false` forever and the second writer never commits, so `require.Eventually` fails after
`lockWait = 10s` ([`:27`](../../integration-test/eventstore_test.go#L27)). **The test cannot run
against the redesign without being rewritten** — and rewriting it means the only pre-existing evidence
for the append-order invariant has to be re-authored by the same person who authored the new
mechanism.

**`TestTheRunnerDeliversEachEventOnceResumesAndRebuilds`**
([`integration-test/projection_test.go:136-182`](../../integration-test/projection_test.go#L136))
constructs its runner with `projection.New(l, store, time.Hour, ...)` and the comment *"An hour
between polls: only the LISTEN notification can wake the runner in time"*
([`:106-107`](../../integration-test/projection_test.go#L106)), then asserts delivery within
`projectionWait = 5 * time.Second` with the message *"a notification wakes the runner for each
append"* ([`:151-152`](../../integration-test/projection_test.go#L151)), and again for the rebuild
replay ([`:167-179`](../../integration-test/projection_test.go#L167)). **This test also cannot run
unchanged against the redesign.** Either you lower the poll interval — in which case it no longer
proves a notification woke anything — or you accept that [spec:202-203](../../tasks/orm-migration-spec.md#L202)'s
success criterion "the integration suite passes … unchanged in behaviour" is unmeetable as written.

So: [spec:183-184](../../tasks/orm-migration-spec.md#L183) says the new concurrency tests "need a
database of their own, because an isolated context is one connection" — i.e. `anttest.Isolate` is
unusable, and the redesign's entire evidence base is **new test code written by the implementer of
the new mechanism**, for three new mechanisms, on top of four unresolved verification items
([spec:231-237](../../tasks/orm-migration-spec.md#L231)) of which three bear directly on those
mechanisms (`FirstOrCreate` locking, `NoWait` distinguishability, `uuid` keys).

Versus the raw path: **zero new concurrency code.** The statements are identical, `db.Tx` commits and
rolls back the way `InTx` does ([`tx.go:26-28`](../../pkg/postgres/tx.go#L26) →
[spec:58-61](../../tasks/orm-migration-spec.md#L58)), advisory `*_xact_*` locks release at commit
regardless of which library began the transaction, and both integration tests keep running unmodified
and keep being evidence. The one thing that could go wrong (handle routing, §4) is already guarded.

The bug I would most expect a first pure-ORM implementation to ship is not exotic. It is `TryLock`
returning `false, nil` on `ant.ErrNotFound`, which [`report`](../../internal/repo/persistent/projection/runner.go#L196)
suppresses without a log line, parking a subscriber silently forever (§2.2). The natural code shape
(`if err != nil { return false, err }`) is wrong in the opposite direction, and nothing in the
existing suite would catch it because no existing test exercises a missing `subscriber_locks` row.

---

## 6. Where this position is weakest

1. **It fails the spec's success criterion 2 as written.** [spec:199](../../tasks/orm-migration-spec.md#L199):
   *"no raw SQL strings in `internal/` or `pkg/`"*, and [spec:154](../../tasks/orm-migration-spec.md#L154):
   *"no string SQL anywhere in application code."* My position keeps three to five such strings. If
   the maintainer treats "zero raw SQL" as a hard requirement rather than a preference, this argument
   loses on values, not on engineering, and no amount of evidence changes that. I am arguing to
   **change the criterion**, which is the maintainer's call. I would rather say so than pretend
   otherwise.
2. **The latency argument for `pg_notify` is weak at the default 1s poll.** I have said so in §3.1.
   The case for keeping notifications is the rebuild wake-up, the degree-of-freedom loss, the
   observability signal, and the existing tests — not sub-second delivery.
3. **Keeping `LISTEN` means keeping a native `*pgx.Conn` beside a `database/sql` pool.** Two
   connection types, one outside ant's pool accounting, no ant/otelsql tracing on it
   ([spec:63-64](../../tasks/orm-migration-spec.md#L63) acknowledges the tracing gap). It is ~25 lines
   today with working reconnect logic ([`postgres.go:78-91`](../../internal/repo/persistent/projection/postgres.go#L78)),
   but it is a second connection lifecycle I am asking the project to keep forever.
4. **Hard-codes PostgreSQL into the persistence core.** The spec says portability is not a goal
   ([spec:31](../../tasks/orm-migration-spec.md#L31)), so this is consistent — but if that ever
   changes, these are the first statements to break. `ant.Func` might express them portably
   ([expressions](https://skudra.net/queries/expressions): `ant.Func[V]("name", args...)`), which
   would weaken my "must be raw" claim to "should be raw for legibility". I have not verified
   whether `ant.Func` handles a `void`-returning function or composes with a `hashtext(?)::bigint`
   argument. Note that ant's own docs, for the advisory-lock case specifically, show `ant.Raw` and
   not `ant.Func`.
5. **Two unverified runtime details** (§4): `Exec` on a `SELECT`-returning-void, and `ant.Raw` on a
   `tx` handle routing to the transaction. Both are testable in an afternoon; both are the kind of
   thing you find out at runtime, which is the honest cost of raw SQL.
6. **The "3 to 5" count could become "5 to 7".** `InsertClaim` and `EnsureCheckpointAtHead` may both
   resist the ORM. If the pure-ORM path has to keep two raw statements anyway, its purity argument
   weakens — but so does the idea that this is a clean binary.

---

## 7. What I would change in the spec

1. **Amend [spec:199](../../tasks/orm-migration-spec.md#L199) and [spec:154](../../tasks/orm-migration-spec.md#L154)**
   from "no raw SQL" to: *"no raw SQL except a single audited file of PostgreSQL coordination
   statements (`pg_advisory_xact_lock`, `pg_try_advisory_xact_lock`, `pg_notify`, and the rebuild
   `TRUNCATE`), each with a comment naming the invariant it protects and each covered by an
   integration test."* Keep the list closed and reviewable.
2. **Delete [spec:91-93](../../tasks/orm-migration-spec.md#L91) and [spec:215-222](../../tasks/orm-migration-spec.md#L215)** —
   no `event_store_lock`, no `subscriber_locks`, no head poller. This also removes the
   [spec:191](../../tasks/orm-migration-spec.md#L191) boundary conflict and the seed-row outage risk
   in one stroke.
3. **Keep `Postgres.Connect` and `LISTEN`** ([spec:62](../../tasks/orm-migration-spec.md#L62)), and
   keep `NotifyEvents` in [`rebuild.go:63`](../../internal/repo/persistent/projection/rebuild.go#L63)
   where it carries the most value.
4. **Keep `InsertClaim` raw** until `ant`'s conflict API is shown to express a general conflict
   `WHERE`; move it to `Upsert` only when it can be, and do not use `FirstOrCreate` here.
5. **Spike `EnsureCheckpointAtHead`** with `InsertFrom` + `ant.Project`/`ant.IntoExpr` +
   `WithConflict(DoNothing)`. If one statement falls out, take it; if not, keep it raw.
6. **Keep `TRUNCATE` raw** as one multi-table statement, for the deadlock-freedom reason in §1.3.
7. **Keep both integration tests byte-identical.** They are the acceptance gate and the evidence;
   if a redesign forces them to change, that is a finding about the redesign, not about the tests.
8. **Add one new test**, because the raw path has one genuine new risk: assert that
   `ant.Raw` on the `tx` handle runs on the transaction's connection — e.g. take the advisory lock
   through `ant.Raw` inside `db.Tx`, then assert from a second connection that
   `pg_locks` shows it ungranted for the first. That is the same shape as the existing
   `waitingForAnAdvisoryLock` helper and closes the one hole in my position.
