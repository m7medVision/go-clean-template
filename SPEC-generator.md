# Spec: generator

Module id: `generator`. Index: [SPEC.md](SPEC.md). Depends on `entity`, `repo`, and `transports`.

## Objective

`make new-domain` and `make new-usecase` write the tree in [SPEC.md](SPEC.md). A domain generated after this change matches the hand-moved task domain. The goldens in `tools/gen/testdata/golden` match the templates.

## Templates

Domain templates today write flat files:

- `internal/entity/{{.Name.Snake}}.go` and the aggregate and events files beside it
- `internal/repo/{{.Name.Snake}}.go`
- `internal/controller/restapi/v1/{{.Name.Pkg}}/*.go` in one package
- the same flat package for `grpc/v1` and `graphql`

They write instead:

- `internal/entity/{{.Name.Pkg}}/` for the read model, aggregate, and events
- an edit to `internal/entity/catalog/catalog.go` that adds the domain's `*Events()` to `EventTypes`
- `internal/repo/{{.Name.Pkg}}/` for the port, with a `go:generate` line that lands in `repomock/`
- REST, gRPC, and GraphQL operation files under `command/` or `query/` according to the use case kind
- `api/` plus `routes.go` or `server.go` when the generated domain has both sides, which the stock CRUD domain does

Use case templates today patch `controller.go` inside the domain folder (`edits/.../controller.go.NewRoutes.tmpl`). They patch `routes.go`, or the query-only constructor when the domain has no commands, and they write the new operation file into `command/` or `query/`.

`internal/app/{{.Name.Snake}}.go` stays one file in package `app`.

`internal/usecase/{{.Name.Pkg}}/command` and `query` stay as they are.

## Goldens and checks

Update `tools/gen/testdata/golden/domain`, `usecase-command`, and `usecase-query` to the new paths. `make gen-check` runs, from `tools/gen`:

```
golangci-lint run --config ../../.golangci.yml ./...
go test -race ./...
go mod tidy -diff
```

`make gen-e2e` generates a domain into a throwaway worktree and tests it. It passes after the template change.

## Success criteria

- `make gen-check` passes.
- `make new-domain name=invoice dry-run=1` lists `internal/entity/invoice/`, `internal/repo/invoice/`, and `internal/controller/restapi/v1/invoice/command/` (and `query/`, `api/`, `routes.go`).
- `make new-usecase domain=task name=archive-task kind=command dry-run=1` lists the command file under `internal/controller/restapi/v1/task/command/` and a patch to `routes.go`, not to a flat `controller.go`.
- The dry runs do not write files.

## Boundaries

The generator does not gain a new flag. `transports=` still selects a subset of `rest,grpc,graphql`. A transport that is not selected writes no folder for that transport.
