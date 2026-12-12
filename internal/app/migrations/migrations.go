package migrations

import "embed"

// FS holds the ant migrations: the versions folder at its root.
//
//go:embed versions
var FS embed.FS
