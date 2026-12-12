# Spec: seed

Module id: `seed`. Index: [SPEC.md](SPEC.md). Depends on `entity`.

## Objective

Split the development dataset into `internal/seed/user` and `internal/seed/task`. The orchestrator in package `seed` still runs users first, then tasks, and a second run still adds nothing.

Only users and tasks are seeded today. This module does not add seeders for exchange, passkey, oidc, mail, analytics, or flags.

## Shape

```
internal/seed/
  seed.go          package seed — Env, Seeder, and the ordered steps
  user/            package user — the users step
  task/            package task — the tasks step
```

`users.go` and `tasks.go` share a `dataset` today: the faker, and the user ids the tasks step reads. That shared state moves to a value package `seed` owns and passes into each step. `seed/task` does not import `seed` (that would cycle). The user ids are an argument on the task step.

```go
package seed

func dataset() []Seeder {
	d := &run{}
	return []Seeder{
		{Name: "users", Run: func(ctx context.Context, env Env) error { return userseed.Run(ctx, env, d) }},
		{Name: "tasks", Run: func(ctx context.Context, env Env) error { return taskseed.Run(ctx, env, d) }},
	}
}
```

The argument type that carries user ids lives in package `seed` only if the step packages do not need to name it. If they do, it lives in a type both can import without importing `seed`. A small struct defined in each call, or a `seed/data` package, is acceptable. The struct stays unexported to the rest of the module if the steps are the only callers. Prefer passing `[]string` of user ids into the task step over a new package, if that is all the task step reads.

Commands the seeders send stay the use case commands they send today (`usecase/user/command`, `usecase/task/command` and `query`).

## Success criteria

- `go test -race ./internal/seed/...` passes.
- The users step still skips an email that already exists.
- The tasks step still skips a user who already has a task.
- `internal/seed` root has no `users.go` and no `tasks.go`.
- No new seeder file exists for a domain other than user and task.

## Boundaries

`internal/app/seed.go` may change its import of the seed package if the constructor signature changes. It does not gain domain logic.
