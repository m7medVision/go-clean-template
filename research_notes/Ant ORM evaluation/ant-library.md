# Ant ORM Evaluation

Checked: **2026-12-11**. Scope: upstream Ant v0.7.0 source/release/docs and this template’s checked-in database setup. Facts and inferences are distinguished below.

## What Ant provides, and how it compares with sqlc and Goose

### Takeaway

Ant is a reflection/model-driven typed ORM and query builder, not a sqlc-style SQL-to-Go generator. It can cover common query/write and unit-of-work behavior, and v0.7.0 newly adds schema diff/migration tooling across the five advertised databases. It is not a drop-in replacement for this repository’s SQL-first persistence layer, nor does its migration workflow appear to be a feature-for-feature Goose replacement (notably, Ant’s documented workflow uses forward-only migrations).

### Cited Findings

- Ant describes itself as a typed ORM with plain structs, compiler-checked field queries, change tracking, and no code generation. Its examples use `ant.Fields[T]()` field probes and `ant.Table[T]`; README lists joins, projections, aggregates, CTEs, window functions, eager relation loading, CRUD/bulk writes, and raw SQL. [Ant README](https://github.com/skudra-go/ant/tree/v0.7.0#readme); [query condition docs](https://skudra.net/queries/conditions); [raw.go](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go)
- The README’s advertised dialects are PostgreSQL, MySQL, MariaDB, SQLite, and SQL Server. PostgreSQL gets the broadest feature coverage; per-dialect syntax/feature differences and refusals are documented. [Ant README](https://github.com/skudra-go/ant/tree/v0.7.0#databases); [database feature matrix](https://skudra.net/reference/databases)
- Struct reflection supplies the model/schema definition; the `schema` package represents schema objects and diffs schemas into SQL. Ant’s v0.7.0 release says `diff`, `up`, `status`, `drift`, `script`, `EnsureCreated`, and `SchemaOf` are supported on all five databases. The release describes snapshot-based diffs, reviewable plain SQL, and database-specific DDL handling. [schema/schema.go](https://github.com/skudra-go/ant/blob/v0.7.0/schema/schema.go); [v0.7.0 release notes](https://github.com/skudra-go/ant/releases/tag/v0.7.0)
- The v0.7.0 release says its migration support is now composed of replaceable `Names`, `Types`, `DDL`, `Inspector`, and `Runner` parts; it also records breaking changes to the migration API. [v0.7.0 release notes](https://github.com/skudra-go/ant/releases/tag/v0.7.0)
- Ant supports transactions through `Tx`/`Begin`, nested savepoints, isolation options, retry options, and context-bound transactions. Its transaction docs state that `Tx` commits on nil, rolls back on returned error or panic, returns the callback error, and that canceling the context rolls back. [transaction docs](https://skudra.net/transactions); [ant.go](https://github.com/skudra-go/ant/blob/v0.7.0/ant.go)
- Query execution and raw query APIs accept `context.Context`; raw reads/writes execute through `QueryContext`/`ExecContext`. The docs show context-aware methods throughout. [raw.go](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go); [pkg.go.dev v0.7.0](https://pkg.go.dev/github.com/skudra-go/ant@v0.7.0)
- Normal conditions use typed field pointers and bound values. The `Cond` implementation builds parameter nodes; `SQLCond` documentation warns not to construct SQL text from untrusted values. `Raw` likewise says to pass arguments rather than interpolate untrusted values. [cond.go](https://github.com/skudra-go/ant/blob/v0.7.0/cond.go); [raw.go](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go)
- Ant has a bulk-write no-condition guard (`ErrNoCondition`), an explicit `Unfiltered` opt-in, errors for unsupported dialect features, plus helpers such as `KindOf`, SQLSTATE normalization, `IsUniqueViolation`, and `FailedSQL` (which returns SQL with placeholders, not bound values). [errors.go](https://github.com/skudra-go/ant/blob/v0.7.0/errors.go); [errors_kind.go](https://github.com/skudra-go/ant/blob/v0.7.0/errors_kind.go); [raw.go](https://github.com/skudra-go/ant/blob/v0.7.0/raw.go)
- Ant’s README advertises no generation step; the separate `antvet` tool checks mistakes not necessarily caught by Go’s type checker. Its README comparison itself says sqlc catches some mistakes at `sqlc generate` time, not necessarily compile time. [Ant README](https://github.com/skudra-go/ant/tree/v0.7.0#what-the-compiler-catches); [CI workflow](https://github.com/skudra-go/ant/blob/v0.7.0/.github/workflows/pr-ci.yml)
- sqlc generates typed code from developer-written SQL and schema. Its official docs explicitly state sqlc does **not** perform migrations; it can parse Goose and other migration files as schema input. [sqlc README](https://github.com/sqlc-dev/sqlc#readme); [sqlc DDL/migrations docs](https://docs.sqlc.dev/en/latest/howto/ddl.html)
- Goose is a dedicated CLI/library for versioned SQL and Go-function migrations. Its documented commands include apply/status/version and rollback (`down`, `down-to`, `redo`, `reset`); SQL migrations support optional `Up` and `Down` sections, embeds, and per-file no-transaction behavior. [Goose README](https://github.com/pressly/goose#readme); [Goose commands](https://pressly.github.io/goose/documentation/cli-commands/)
- Ant’s hosted migration guide says migrations are ordinary SQL and can be run by another tool; it describes no down migrations and recommends a new migration to undo changes. **However**, the guide is stale: it says “PostgreSQL only, for now,” whereas v0.7.0 release notes (released 2026-12-11) explicitly add migrations on all five databases. Site navigation/API links also still identify v0.6.0. Prefer the tagged v0.7.0 release/source for version-specific capabilities and verify docs against the tag. [hosted migration guide](https://skudra.net/migrations/overview); [v0.7.0 release notes](https://github.com/skudra-go/ant/releases/tag/v0.7.0)

### Inferences

- Ant could replace some repository/query boilerplate if the project wanted ORM-style struct queries and unit-of-work tracking, but it does not preserve the current “SQL files are the query source of truth; generate Go wrappers” workflow. Its raw-query API can retain handwritten SQL selectively, but query generation would still be a code redesign.
- Treat Ant’s new migration commands as a separate migration-tool choice, not as evidence that Goose should automatically be removed. Ant’s v0.7 migration release is brand new; its docs describe a different snapshot/diff, plain forward SQL, and status/drift workflow, while Goose offers explicit down/redo commands and supports SQL plus Go migrations.
- Because Ant’s query and migration surfaces differ by dialect and PostgreSQL gets the most features, the advertised portability is not a guarantee that PostgreSQL-specific SQL/features in an application will become portable.

### Gaps

- No independent compatibility test was performed by migrating this application’s schema or translating its repository queries. The v0.7.0 release notes and CI are evidence of Ant’s own support, not proof this template’s SQL maps directly.
- The hosted documentation is version-stale around v0.7 migration support; detailed v0.7-specific migration behavior should be checked directly against tagged source/release before adopting it.

## Maturity, test coverage, release, dependency, and license signals

### Takeaway

Ant has substantial source, docs, CI, tests, and an active recent release cadence, but it remains pre-1.0 and v0.7.0’s migration expansion is only just released. It is MIT-licensed and its Go requirement matches this repository, but its API churn and lower ecosystem adoption are material evaluation risks relative to the established sqlc/Goose combination.

### Cited Findings

- The latest tagged/pkg.go.dev release checked is v0.7.0; pkg.go.dev marks it **not stable** and reports publication on Dec. 10 UTC. GitHub lists v0.7.0 as latest, released Dec. 11, 2026, following v0.6.0 on Nov. 28. README also explicitly says Ant is pre-1.0 and API may change. [pkg.go.dev v0.7.0](https://pkg.go.dev/github.com/skudra-go/ant@v0.7.0); [GitHub releases](https://github.com/skudra-go/ant/releases); [README](https://github.com/skudra-go/ant/tree/v0.7.0#whats-missing)
- The v0.7.0 release includes migration API breaking changes and lists a set of fixes/features and multiple external contributors; recent releases also list breaking changes. [v0.7.0 release](https://github.com/skudra-go/ant/releases/tag/v0.7.0); [GitHub releases](https://github.com/skudra-go/ant/releases)
- The tagged `go.mod` declares `go 1.27` and direct dependencies including pgx/v5, go-sql-driver/mysql, go-mssqldb, modernc SQLite, google UUID, decimal, and testify. pkg.go.dev reports 36 imported modules for the package. [Ant go.mod](https://github.com/skudra-go/ant/blob/v0.7.0/go.mod); [pkg.go.dev v0.7.0](https://pkg.go.dev/github.com/skudra-go/ant@v0.7.0)
- Ant uses `database/sql` internally (`*sql.DB`, `sql.Open`, `PingContext`) and asks applications to import the database driver. [ant.go](https://github.com/skudra-go/ant/blob/v0.7.0/ant.go); [README install section](https://github.com/skudra-go/ant/tree/v0.7.0#install)
- Tests include unit tests, feature tests, conformance/matrix tests and the `anttest` helpers (`Isolate`, JSON fixture loading, factories). The CI workflow runs the broad test suite/race tests against PostgreSQL, with separate SQLite, MySQL, MariaDB, and SQL Server jobs; README says the full feature suite is PostgreSQL-only and other dialects have smaller suites. [CI workflow](https://github.com/skudra-go/ant/blob/v0.7.0/.github/workflows/pr-ci.yml); [anttest package docs](https://pkg.go.dev/github.com/skudra-go/ant@v0.7.0/anttest); [README](https://github.com/skudra-go/ant/tree/v0.7.0#whats-missing)
- Ant documents a real-database testing philosophy, not an in-memory fake. It provides rollback-isolated transactions, fixtures/factories, SQL inspection and dry-run support. [testing docs](https://skudra.net/testing); [anttest package docs](https://pkg.go.dev/github.com/skudra-go/ant@v0.7.0/anttest)
- The tagged license is MIT. [LICENSE](https://github.com/skudra-go/ant/blob/v0.7.0/LICENSE)

### Inferences

- Ant’s Go 1.27 requirement is compatible with the template’s `go 1.27.3`; it is not blocked by the current language/toolchain version. [Template `go.mod`](../../go.mod); [Ant `go.mod`](https://github.com/skudra-go/ant/blob/v0.7.0/go.mod)
- Expect migration and query API churn until Ant reaches a stable major release; the just-added multi-dialect migration layer merits focused evaluation before entrusting production schema changes to it.
- Since Ant’s module includes multiple database drivers and its current imported-by count is unavailable/zero on pkg.go.dev, source availability and CI maturity look stronger than evidence of broad downstream adoption. This is a risk signal, not proof of quality or lack thereof.

### Gaps

- No independent adoption, security audit, production incident history, or performance benchmark was validated. README benchmark numbers are upstream’s own benchmark and were not reproduced.
- The inspected `go.mod` gives module dependencies but does not by itself establish which are pulled into a consuming binary for every chosen use; assess the actual app build graph if size/supply-chain footprint matters.

## Fit with this Go template and decision-relevant comparison

### Takeaway

For this template, a wholesale Ant replacement would touch more than ORM selection: it would replace an established pgx-native SQL/query path, tests, generators, and migration deployment conventions. The evidence supports **not replacing both sqlc and Goose as a single presumed substitution**. Evaluate Ant as an optional query/data-access redesign and evaluate its v0.7 migration system independently; retaining Goose (at least during any ORM experiment) avoids conflating the risks.

### Cited Findings

- This repository is already Go 1.27.3, uses PostgreSQL in sqlc config, reads Goose migration files as sqlc schema, and generates `pgx/v5` query code into `internal/repo/persistent/queries`. `Makefile` exposes `make sqlc`. [Template `go.mod`](../../go.mod); [`sqlc.yaml`](../../sqlc.yaml); [`Makefile`](../../Makefile)
- Goose is runtime-integrated: `pkg/migrate/migrate.go` opens PostgreSQL via pgx stdlib, builds a Goose provider with a PostgreSQL session locker and embedded `fs.FS`, and exposes `Up`, `DownTo`, `Version`, and `Status`. [`pkg/migrate/migrate.go`](../../pkg/migrate/migrate.go)
- Current SQL is not merely ordinary CRUD: the event-store query file uses `pg_advisory_xact_lock`, `pg_notify`, PostgreSQL `jsonb`/casts, `ANY(...::text[])`, `ON CONFLICT`, and PostgreSQL-specific semantics. [`internal/repo/persistent/queries/eventstore.sql`](../../internal/repo/persistent/queries/eventstore.sql)
- The baseline Goose migration explicitly creates PostgreSQL types/features including `bigserial`, `uuid`, `jsonb`, `bytea`, `timestamptz`, `numeric`, and `character varying`; it has explicit Goose Up/Down sections. [`internal/app/migrations/00001_baseline.sql`](../../internal/app/migrations/00001_baseline.sql)
- Repositories and transaction wiring use pgx interfaces and pgx-specific types/errors; `pkg/postgres/tx.go` defines the interface sqlc-generated queries consume and uses context-carried `pgx.Tx`. [`pkg/postgres/tx.go`](../../pkg/postgres/tx.go); [generated query package](../../internal/repo/persistent/queries/db.go)
- The template’s `sqlc.yaml` contains explicit Go type overrides for UUID, timestamps, domain types, decimal and JSON data. Replacing sqlc therefore means reproducing these mappings and query contracts in model declarations/repository code. [`sqlc.yaml`](../../sqlc.yaml)
- The template’s module/tool declaration includes sqlc as a Go tool, pgx and Goose as dependencies. Ant itself uses `database/sql`; the template currently relies on pgx-native pool/connection APIs and OpenTelemetry pgx tracing in `pkg/postgres`. [`go.mod`](../../go.mod); [`pkg/postgres/postgres.go`](../../pkg/postgres/postgres.go); [Ant `ant.go`](https://github.com/skudra-go/ant/blob/v0.7.0/ant.go)

### Inferences

- **sqlc replacement cost: high.** It would require moving handwritten `.sql` queries into Ant’s query DSL or raw-query wrappers, mapping current entities and special types, replacing sqlc’s generated `Querier` interface (used by repositories/projector tests), and revisiting infrastructure that expects pgx-native APIs. Ant can express many query forms and can run raw SQL, so a staged/hybrid approach is plausible; current PG-specific event-store semantics are a strong reason not to assume every query should be translated.
- **Goose replacement cost/risk: medium-to-high and independent.** Ant v0.7 can generate/apply migration SQL, but its versioned snapshot/diff workflow differs from the checked-in Goose Up/Down migration history and current Goose provider/session lock. Current schema adoption and migration-history preservation need a concrete migration plan. Do not remove Goose based on Ant’s ORM feature list.
- **Potential staged decision:** retain Goose and current SQL/sqlc for core PostgreSQL-specific services; prototype Ant on a bounded read/write domain, compare ergonomics and integration with `pgxpool`, tracing, errors, repositories, and test patterns. Then separately assess whether Ant’s new migration tooling is suitable for the deployment/rollback process.
- The template’s current Go version removes one obvious compatibility blocker. The larger fit question is architecture: Ant’s generic `ant.Context`/`Table[T]`, reflection, sessions, and `database/sql` abstraction versus this template’s explicit pgx + SQL + generated interfaces.

### Gaps

- No source diff or prototype was made (per no-code-change constraint), so exact implementation effort, performance, compatibility with existing pgx-based tracing/pool setup, and ability to preserve all repository contracts remain unmeasured.
- The migration rollback/lock/deployment semantics in Ant v0.7 should be confirmed from its tagged CLI/runtime source and tested against this project’s PostgreSQL setup; the externally hosted migration guide is currently stale and still reflects v0.6.
