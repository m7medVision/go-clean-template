# Spec: transports

Module id: `transports`. Index: [SPEC.md](SPEC.md). Depends on `entity`.

## Objective

Split REST, gRPC, and GraphQL handlers into `command/` and `query/` for every domain that has that side. Route paths, proto methods, GraphQL fields, status codes, and response bodies stay the same.

Worker handlers under `internal/controller/worker` stay one file per queue. Mail and analytics have no REST, gRPC, or GraphQL handlers, so this module does not add folders for them.

## Where command and query already live in the use case

The handler follows the use case it calls.

| Domain | Commands | Queries |
|---|---|---|
| task | create, update, transition, delete, set attributes | get, list, list all |
| user | register | log in, profile |
| passkey | finish registration, finish login, rename, delete | begin registration, begin login, list |
| exchange | convert | history |
| oidc | finish | begin, status |
| flags | — | get flags |

GraphQL coverage today is task (both sides), exchange (history), and flags (get). gRPC coverage today is task, user, and exchange. REST coverage is all six rows.

## Package shape

Both sides on one transport:

```
<transport>/<domain>/
  api/         request, response, and the shared handler value
  command/     Mount or the command methods
  query/       Mount or the query methods
  routes.go    REST: NewRoutes. Imports api, command, and query.
  server.go    gRPC: the type that implements the generated server
```

One side only: that side's folder holds the constructor and the request and response types. No `api/` directory and no empty opposite folder. Flags REST is `restapi/v1/flags/query` with `NewRoutes` in package `query`. `internal/app/flags.go` imports that package.

Import direction, both sides:

- `command` and `query` import `api`.
- `routes.go` / `server.go` import `api`, `command`, and `query`.
- `command` and `query` do not import the parent package.

The `api` import is aliased `httpapi` in REST files whose parameter is already named `api`.

### gRPC

The generated server interface is one type with every method. `server.go` embeds the command handler and the query handler, plus `Unimplemented*Server`, and promotion supplies the methods:

```go
type Server struct {
	v1.UnimplementedTaskServiceServer
	command.Handler
	query.Handler
}
```

Method names on the two handlers do not overlap. Response constructors used by both sides live in `api`.

### GraphQL

`internal/controller/graphql/resolver.go` embeds each domain's `Query` and `Mutation`. After the split it embeds `query.Query` and `command.Mutation` through aliases, the same way it aliases `task.Query` today.

GraphQL handlers do not share a local response type, so task GraphQL has `command/` and `query/` and no `api/`. `result` stays on `Mutation`. `page` stays with `Query`.

gqlgen writes no resolver bodies (`gqlgen.yml` has no resolver section). Moving a method to another package is enough, as long as the embedded type still has the method the schema requires. A missing method fails `go build` with `missing method`.

## App wiring

`internal/app/<domain>.go` keeps calling one constructor per transport. When `NewRoutes` moves to package `query` because the domain is query-only, the app file imports that package. When both sides exist, the app file keeps importing the parent package that owns `NewRoutes` or `New`.

## Success criteria

- `go test -race ./internal/controller/...` passes.
- `go build ./...` passes.
- Task REST contains `api/`, `command/`, `query/`, and `routes.go`. Flags REST contains `query/` and does not contain `command/` or `api/`.
- An existing handler test, run unchanged aside from imports, still asserts the same status code and body for create task, get task, register, and convert.
- `internal/controller/worker` has the same files it has before this module.

## Boundaries

This module does not change `tools/gen` (that is module `generator`) and does not change route paths or schema field names.
