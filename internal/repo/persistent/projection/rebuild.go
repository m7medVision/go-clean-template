package projection

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

var errUnknownTable = errors.New("unknown table")

// ErrUnknownProjector is a rebuild of a name no projector has. An event handler is never rebuilt:
// replaying it would repeat its side effects, such as sending every welcome email again.
var ErrUnknownProjector = errors.New("projection: unknown projector")

// Rebuild empties the tables of the projector called name and resets its checkpoint, in one
// transaction, and writes an outbox row so the worker's relay wakes the runner, which then replays
// every event into them. Until it catches up, reads from those tables are incomplete.
//
// It refuses with eventstore.ErrImportPending while any of importers has not run: they read the
// read-model tables, so emptying one would lose the rows they have still to import.
func Rebuild(
	ctx context.Context, db *antdb.DB, name string, projectors []Projector, importers []eventstore.Importer,
) error {
	i := slices.IndexFunc(projectors, func(p Projector) bool { return p.Name() == name })
	if i < 0 {
		return fmt.Errorf("%w: %q; known: %s", ErrUnknownProjector, name, strings.Join(projectorNames(projectors), ", "))
	}

	if err := eventstore.RequireImported(ctx, db, importers...); err != nil {
		return fmt.Errorf("projection - Rebuild %s: %w", name, err)
	}

	return rebuild(ctx, db, projectors[i])
}

func rebuild(ctx context.Context, db *antdb.DB, p Projector) error {
	err := db.InTx(ctx, func(ctx context.Context) error {
		for _, table := range p.Tables() {
			if err := emptyTable(ctx, db, table); err != nil {
				return fmt.Errorf("projection - Rebuild %s: %w", p.Name(), err)
			}
		}

		if err := resetCheckpoint(ctx, db, p.Name()); err != nil {
			return fmt.Errorf("projection - Rebuild %s: %w", p.Name(), err)
		}

		if err := db.Context(ctx).Outboxes.Insert(ctx, &models.Outbox{}); err != nil {
			return fmt.Errorf("projection - Rebuild %s - Outboxes.Insert: %w", p.Name(), err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("projection - Rebuild %s: %w", p.Name(), err)
	}

	return nil
}

func resetCheckpoint(ctx context.Context, db *antdb.DB, name string) error {
	_, err := db.Context(ctx).ProjectionCheckpoints.
		Where(ant.Eq(&models.ProjectionCheckpoints.Name, name)).
		Update(ctx,
			ant.Set(&models.ProjectionCheckpoints.Position, int64(0)),
			ant.Set(&models.ProjectionCheckpoints.UpdatedAt, time.Now().UTC()),
		)
	if err != nil {
		return fmt.Errorf("ResetCheckpoint: %w", err)
	}

	return nil
}

// emptyTable deletes every row of a projector's table. The names are the projector's own, and the
// projector lists a child table before the table it references.
func emptyTable(ctx context.Context, db *antdb.DB, table string) error {
	m := db.Context(ctx)

	var err error

	switch table {
	case "exchange_history":
		err = m.ExchangeHistories.Truncate(ctx)
	case "tasks":
		err = m.Tasks.Truncate(ctx)
	case "user_identities":
		err = m.UserIdentities.Truncate(ctx)
	case "users":
		err = m.Users.Truncate(ctx)
	case "webauthn_credentials":
		err = m.WebauthnCredentials.Truncate(ctx)
	default:
		return fmt.Errorf("empty %s: %w", table, errUnknownTable)
	}

	if err != nil {
		return fmt.Errorf("empty %s: %w", table, err)
	}

	return nil
}
