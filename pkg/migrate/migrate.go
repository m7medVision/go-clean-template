// Package migrate applies the ant migrations built into the binary.
package migrate

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/m7medvision/go-clean-template/pkg/antdb"
	antmigrate "github.com/skudra-go/ant/migrate"
)

// _poolSize is the pool the migrator opens: it runs one statement at a time.
const _poolSize = 2

// Migrator applies the migrations of a file system to a database.
type Migrator struct {
	db   *antdb.DB
	fsys fs.FS
}

// Open connects to the database at url and reads migrations from fsys, which holds the versions and
// code folders at its root. It waits for the database the way the application does.
func Open(ctx context.Context, url string, fsys fs.FS) (*Migrator, error) {
	db, err := antdb.Open(ctx, url, _poolSize)
	if err != nil {
		return nil, fmt.Errorf("migrate - Open: %w", err)
	}

	return &Migrator{db: db, fsys: fsys}, nil
}

// Up applies every pending migration.
func (m *Migrator) Up(ctx context.Context) error {
	if err := antmigrate.Up(ctx, m.db.Context(ctx), antmigrate.Config{FS: m.fsys}); err != nil {
		return fmt.Errorf("migrate - Up: %w", err)
	}

	return nil
}

// Close closes the connection.
func (m *Migrator) Close() error {
	m.db.Close()

	return nil
}
