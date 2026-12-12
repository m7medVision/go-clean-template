# Spec: entity

Module id: `entity`. Index: [SPEC.md](SPEC.md).

## Objective

Move each domain's types, aggregate, and events into `internal/entity/<domain>` while the shared kernel stays in package `entity`. Callers import the domain package. Rules, events, and snapshots behave as they do now.

## What moves

| Package | Files that move |
|---|---|
| `internal/entity/task` | `task.go`, `task_aggregate.go`, `task_events.go`, and their tests |
| `internal/entity/user` | `user.go`, `user_aggregate.go`, `user_events.go`, and their tests |
| `internal/entity/passkey` | `passkey.go`, `passkey_aggregate.go`, `passkey_events.go`, and their tests |
| `internal/entity/exchange` | `exchange.go`, `exchange_aggregate.go`, `exchange_events.go`, and their tests |
| `internal/entity/mail` | `email.go`, `email_welcome.go`, and their tests |
| `internal/entity/flag` | `flag.go` |

Kernel stays in `internal/entity` as package `entity`:

- `aggregate.go`, `event.go`, `errors.go`, `page.go`, `limit.go`, `client.go`, `role.go`
- the tests of those files

`Role` and `Principal` stay in the kernel. Queries in every domain authorize with them. `entity/user` imports `entity` for `Role`.

`email.go` and `email_welcome.go` move together to `entity/mail`. `EmailTypes` names `WelcomeEmail`. Splitting the registry from the concrete type would make package `entity` import `entity/mail` while `entity/mail` imports `entity`. The same cycle moves `EventTypes` to `internal/entity/catalog`: domain packages import `entity`, so the list of their events cannot live in `entity`. Each domain move adds its `*Events()` call there and drops it from the previous package.

Domain sentinel errors are `*entity.Error`. `newError` stays unexported. Domain packages call `entity.NewError`.

`internal/entity/analytics` and `internal/entity/mongo/task` stay where they are. `mongo/task` embeds the task read model, so it imports `internal/entity/task` under the alias `taskentity`. Both packages are named `task`.

## Aggregate hook

`Aggregate.base` becomes exported `Base`. `Record`, `Replay`, and `Saved` call `Base`. Domain aggregates embed `entity.AggregateBase` and implement `entity.Aggregate` from their own package.

`AggregateBase.version` and `AggregateBase.pending` stay unexported. A domain package cannot append an event except by calling `Record`.

## gqlgen

`internal/controller/graphql/gqlgen.yml` autobinds `internal/entity` only. After a type leaves that package, autobind the package it moved to, and point any explicit `models:` entry at the new path.

Known explicit entries today:

- `TaskStatus` → `internal/entity.TaskStatus` becomes `internal/entity/task.TaskStatus`
- `Task` stays `internal/entity/mongo/task.TaskWithAttributes`
- `TaskAttributes` and `TaskPriority` stay under `internal/entity/mongo/task`

Run `make graphql` in the same task that changes a path the generated code imports. `go build ./...` fails until that generated code matches.

## Success criteria

- `go test -race ./internal/entity/...` passes.
- `go build ./...` passes, including the gqlgen output.
- No file under `internal/entity/*.go` declares `Task`, `User`, `Passkey`, `Conversion`, `Email`, or `Flag`.
- `TaskAggregate` in package `task` implements `entity.Aggregate`.
- A test still proves `Record` queues an event and `Saved` clears it.

## Boundaries

Shared commands, style, and the always/ask/never list are in [SPEC.md](SPEC.md). This module does not move repo ports, handlers, or seed.
