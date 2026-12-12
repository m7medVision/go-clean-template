# Capability Map: Domain folders

Layers stay. Inside each layer, a domain is its own package. REST, gRPC, and GraphQL handlers gain `command/` and `query/` where that domain has both sides. Use case command and query folders already exist and stay as they are.

Someone adding a feature should find a domain by the same name in `entity`, `repo`, `usecase`, `controller`, and `seed`.

## Modules

| Module id | Responsibility | Depends on |
|---|---|---|
| entity | Domain packages under `internal/entity`, export `Aggregate.Base`, rebind gqlgen | — |
| repo | One package per domain port; analytics sink moves under the port | entity |
| seed | `seed/user` and `seed/task` | entity |
| transports | `command/`, `query/`, and `api/` on REST, gRPC, and GraphQL | entity |
| generator | `tools/gen` templates and goldens stamp the new tree | entity, repo, transports |
| docs | Layout pages match the tree the generator writes | generator |

Build order: entity → repo → seed → transports → generator → docs

Module specs: [SPEC-entity.md](SPEC-entity.md), [SPEC-repo.md](SPEC-repo.md), [SPEC-seed.md](SPEC-seed.md), [SPEC-transports.md](SPEC-transports.md), [SPEC-generator.md](SPEC-generator.md), [SPEC-docs.md](SPEC-docs.md).

`repo` and `seed` both depend only on `entity`. They stay sequential because both rewrite imports across the module. `transports` follows `seed` so `internal/app` is not edited by two layers at once.

## Objective

Make each domain findable in one folder per layer, for the person who clones this template and adds a domain. Behavior of the API, the worker, and the seed dataset stays the same. Import paths change. Route paths, proto methods, and GraphQL fields do not.

## Tech stack

Go module `github.com/m7medvision/go-clean-template`. Huma for REST, gRPC, gqlgen (`layout: follow-schema`), ant for Postgres, mockgen for `internal/repo/repomock`. The generator is the separate module in `tools/gen`.

## Commands

```
Test:        make test
One package: go test -race ./internal/entity/task/...
Lint:        make linter-golangci
Build:       go build ./...
GraphQL:     make graphql
Mocks:       make mock
Generator:   make gen-check
Docs:        make docs-check
New domain:  make new-domain name=invoice dry-run=1
```

`make test` is `go test -v -race -covermode atomic -coverprofile=coverage.txt ./config/... ./internal/... ./pkg/...`.

## Target tree

```
internal/entity/                         package entity — kernel only
  aggregate.go event.go errors.go page.go limit.go client.go role.go
  catalog/                               every domain's events, so entity does not import them
  task/ user/ passkey/ exchange/ mail/ flag/
  analytics/  mongo/task/                already packages

internal/repo/
  contracts.go                           package repo — shared ports
  task/ user/ passkey/ exchange/ oidc/ mail/ analytics/
  analytics/sink/                        publisher that is there today as package analytics
  persistent/<domain>/                   SQL adapters, unchanged aside from imports
  repomock/                              one generated package

internal/usecase/<domain>/{command,query,event}/    unchanged

internal/controller/restapi/v1/<domain>/
  api/          only when the domain has commands and queries
  command/      only when it has commands
  query/        only when it has queries
  routes.go     only when both sides exist
internal/controller/grpc/v1/<domain>/    same shape, server.go instead of routes.go
internal/controller/graphql/<domain>/
  command/  query/                       no api package; the root resolver embeds both

internal/seed/
  seed.go
  user/  task/

internal/app/*.go                        one file per domain, same package — not split
```

## Code style

A directory is one package, and the package name is the directory name. Two imports named `task` get an alias. Alias the adapter `persistTaskRepo`, as `internal/app/task.go` already does. Alias the entity `taskentity` when the file's subject is the port or the Mongo document.

`entity.Aggregate` grows an exported `Base` so a domain package can implement it. `version` and `pending` stay unexported. Events are still recorded only through `Record`.

```go
type Aggregate interface {
	StreamID() string
	Apply(e Event)
	Version() int
	Pending() []Event
	Base() *AggregateBase
}

func (a *AggregateBase) Base() *AggregateBase { return a }
```

Handler packages do not import the package that mounts them. Shared HTTP and gRPC types live in `api`. `routes.go` or `server.go` imports `api`, `command`, and `query`. `command` and `query` import `api` only.

```go
package task // routes.go

func NewRoutes(api huma.API, b cqrs.Buses, l *slog.Logger) {
	h := &httpapi.Handler{Commands: b.Commands, Queries: b.Queries, Logger: l}
	command.Mount(api, h)
	query.Mount(api, h)
}
```

The import of the `api` package is aliased `httpapi` so it does not shadow the `huma.API` parameter. The directory name stays `api`.

Unexported constants keep the leading underscore. Constructors take their dependencies. No package-level state and no `init`.

## Testing strategy

Existing tests move with the code they exercise and keep their assertions. A task is done when the packages it touched pass `go test -race` and `go build ./...` still succeeds.

External tests (`package task_test`) that call a public constructor stay beside `routes.go`, `server.go`, or the GraphQL root. Tests of an unexported helper move into the package that owns the helper.

`make graphql` runs in the entity task that changes a type gqlgen names. `make mock` runs in each repo task. `make gen-check` is the generator checkpoint. `make docs-check` is the docs checkpoint.

## Boundaries

- Always: leave `go test` and `go build ./...` green at the end of a task. Update every import of a moved type in that same task. Skip an empty `command/` or `query/` folder. Keep `repomock` as one package.
- Ask first: exporting anything other than `Base` on the aggregate, splitting `internal/app` into packages, moving worker handlers, renaming the `api` directory.
- Never: collapse layers into vertical modules. Put command and query folders inside `entity` or `repo`. Change route paths, proto service methods, or GraphQL field names. Add seeders for domains that have none today.

## Success criteria

- `internal/entity` root contains the kernel files listed in [SPEC-entity.md](SPEC-entity.md) and no domain file.
- `internal/repo` root contains `contracts.go` only.
- `internal/seed` has `user/` and `task/` packages, and `go test -race ./internal/seed/...` passes.
- Task REST, gRPC, and GraphQL each have `command/` and `query/`. Flags, which are query-only, have `query/` and no `command/`.
- `make new-domain name=invoice dry-run=1` prints entity, repo, and handler paths from this tree.
- `make test`, `make linter-golangci`, and `make gen-check` pass.
- [where code goes](site/src/content/docs/concepts/where-code-goes.mdx) and [layout](site/src/content/docs/getting-started/layout.mdx) describe this tree.

## Open questions

None. The shared handler directory is `api`. `internal/app` stays one package.
