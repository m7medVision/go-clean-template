# Spec: docs

Module id: `docs`. Index: [SPEC.md](SPEC.md). Depends on `generator`.

## Objective

The documentation site describes the tree a generated domain actually has. A reader of "where code goes" and "layout" can place a new file without reading the spec.

## Pages

Update the paths and the file trees in:

- `site/src/content/docs/getting-started/layout.mdx`
- `site/src/content/docs/concepts/where-code-goes.mdx`
- `site/src/content/docs/concepts/cqrs.mdx`
- `site/src/content/docs/guides/add-domain.mdx`
- `site/src/content/docs/guides/rest-operation.mdx`
- `site/src/content/docs/guides/grpc-method.mdx`
- `site/src/content/docs/guides/graphql-field.mdx`
- `site/src/content/docs/guides/seed-data.mdx`
- `site/src/content/docs/reference/packages.mdx`

`where-code-goes` today says domain types live in `internal/entity/<name>.go`, ports in `internal/repo/<domain>.go`, and one handler file per operation inside a single domain package. Those three rows change to the packages in [SPEC.md](SPEC.md). The decision table's other rows (use case command and query, factory, worker, `pkg/`) stay.

`layout.mdx` file tree nests `entity/task`, `repo/task`, `seed/user`, and the handler `command/` and `query/` folders. It still shows `app/` as one package with one file per domain.

`add-domain.mdx` shows the generated tree from the updated golden, including `entity/<name>/`, `repo/<name>/`, and handler `command/` and `query/`.

## Success criteria

- `make docs-check` passes.
- None of the pages above tell the reader to add `internal/entity/<name>.go` or `internal/repo/<name>.go` at the layer root.
- The add-domain page's tree includes `command/` and `query/` for a domain generated with the default transports.

## Boundaries

This module does not add a new docs page and does not change the docs site's framework or navigation order, except where a file tree on an existing page gains a nested entry.
