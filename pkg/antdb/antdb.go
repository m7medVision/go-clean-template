// Package antdb opens the application's database as an ant context and carries its transactions in
// the context, so every repository that builds its queries on Context(ctx) joins the one the caller
// opened.
package antdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // the driver ant's pool runs on
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/skudra-go/ant"
	antotel "github.com/skudra-go/ant/contrib/otel"
	"github.com/skudra-go/ant/dialect/postgres"
	"go.opentelemetry.io/otel"
)

const (
	// _attemptTimeout bounds one connection attempt, so a database that drops packets is tried again.
	_attemptTimeout = time.Second
	// _retryInterval is the wait between two attempts.
	_retryInterval = time.Second

	// _invalidAuthorizationClass is the SQLSTATE class of a refused login: a wrong user or password,
	// or a pg_hba.conf rule. _invalidCatalogName is a database that does not exist.
	_invalidAuthorizationClass = "28"
	_invalidCatalogName        = "3D000"
)

// DB is the application's database: an ant context over a pool, and the transactions its callers
// share through the context.
type DB struct {
	db *models.AppDB
}

type txKey struct{}

// Open connects a pool of at most poolSize connections to the database at url. While the database
// cannot be reached it tries again every second, so a binary started beside its database waits for
// it; it gives up when ctx ends, with the last attempt's error. A database that answers and refuses
// the login, or has no database of that name, fails at once: no retry changes that answer.
func Open(ctx context.Context, url string, poolSize int) (*DB, error) {
	pool, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("antdb - Open - sql.Open: %w", err)
	}

	pool.SetMaxOpenConns(poolSize)

	if err = waitFor(ctx, pool); err != nil {
		_ = pool.Close()

		return nil, fmt.Errorf("antdb - Open: %w", err)
	}

	db, err := ant.Wrap[models.AppDB](postgres.Dialect, pool,
		ant.WithInterceptor(antotel.New(otel.Tracer("ant"))))
	if err != nil {
		_ = pool.Close()

		return nil, fmt.Errorf("antdb - Open - ant.Wrap: %w", err)
	}

	return &DB{db: db}, nil
}

// waitFor pings the pool until the database answers: database/sql connects lazily, so without the
// ping an attempt "succeeds" while the database is still down.
func waitFor(ctx context.Context, pool *sql.DB) error {
	for {
		err := ping(ctx, pool)
		if err == nil {
			return nil
		}

		if !retryable(err) {
			return err
		}

		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(_retryInterval):
		}
	}
}

func ping(ctx context.Context, pool *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, _attemptTimeout)
	defer cancel()

	if err := pool.PingContext(ctx); err != nil {
		return fmt.Errorf("pool.PingContext: %w", err)
	}

	return nil
}

// retryable reports whether a failed attempt may succeed later. Anything but the database's own
// answer may: a refused or dropped connection, a server still starting, too many connections.
func retryable(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return true
	}

	return !strings.HasPrefix(pgErr.Code, _invalidAuthorizationClass) && pgErr.Code != _invalidCatalogName
}

// Close closes the pool.
func (d *DB) Close() {
	if d.db != nil {
		_ = d.db.Close()
	}
}

// Context returns the transaction ctx carries, or the shared context when it carries none.
func (d *DB) Context(ctx context.Context) *models.AppDB {
	if tx, ok := ctx.Value(txKey{}).(*models.AppDB); ok {
		return tx
	}

	return d.db
}

// InTx runs fn in one transaction, carried by the context fn receives: every repository that builds
// its queries on Context(ctx) joins it. The transaction commits when fn returns nil and rolls back
// when fn fails or panics. Inside a transaction already, InTx joins it instead of opening a second
// one, and the outermost call decides the outcome.
func (d *DB) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*models.AppDB); ok {
		return fn(ctx)
	}

	return d.db.Tx(ctx, func(tx *models.AppDB) error {
		return fn(ant.InTx(context.WithValue(ctx, txKey{}, tx), tx))
	})
}
