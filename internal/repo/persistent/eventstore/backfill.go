package eventstore

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// ErrImportPending is a change that would lose rows an importer has still to turn into events: a
// rebuild empties the tables the importers read.
var ErrImportPending = errors.New("eventstore: an import has not run yet")

// _legacyMarkerPrefix names the markers v0.3 kept among the checkpoints.
const _legacyMarkerPrefix = `_backfill/`

// Importer reads the rows one domain wrote before it stored events (see Backfill).
type Importer interface {
	Domain() string
	// Import returns one new stream per row, holding the row's *Imported event, with the claims
	// the row holds. It runs inside the backfill's transaction, and anything it writes joins it.
	Import(ctx context.Context) ([]Import, error)
}

// Import is one stream an importer creates: a new aggregate holding its *Imported event, and the
// claims to reserve with it.
type Import struct {
	Aggregate entity.Aggregate
	Claims    []entity.Claim
}

// Backfill runs each importer that has not run before and saves the streams it returns, skipping a
// stream that exists already: its row came from its events. Each importer runs in one transaction
// with its marker in backfill_markers, so it either imports everything and is marked done, or
// nothing and runs again next start. The transaction holds the store's append lock, so with several
// app replicas one imports and the others then find the marker, and no stream can appear between
// the check and the save.
func Backfill(ctx context.Context, db *antdb.DB, store repo.EventStore, importers ...Importer) error {
	// The row every append locks. A later Save finds it, including one this backfill makes.
	if err := EnsureLock(ctx, db); err != nil {
		return fmt.Errorf("eventstore - Backfill - EnsureLock: %w", err)
	}

	// A database upgraded from v0.3 keeps its markers among the checkpoints.
	if err := moveLegacyMarkers(ctx, db); err != nil {
		return fmt.Errorf("eventstore - Backfill - moveLegacyMarkers: %w", err)
	}

	for _, imp := range importers {
		err := db.InTx(ctx, func(ctx context.Context) error { return backfill(ctx, db, store, imp) })
		if err != nil {
			return fmt.Errorf("eventstore - Backfill %s: %w", imp.Domain(), err)
		}
	}

	return nil
}

// moveLegacyMarkers moves the markers v0.3 kept among the checkpoints, named _backfill/<domain>, to
// backfill_markers, so a database upgraded from v0.3 does not import again. Once they have moved,
// it finds none.
func moveLegacyMarkers(ctx context.Context, db *antdb.DB) error {
	// One transaction: a failed insert puts the checkpoints back, so the markers are not lost.
	return db.InTx(ctx, func(ctx context.Context) error {
		legacy, err := db.Context(ctx).ProjectionCheckpoints.
			Where(ant.Like(&models.ProjectionCheckpoints.Name, `\`+_legacyMarkerPrefix+`%`)).
			DeleteReturning(ctx)
		if err != nil {
			return fmt.Errorf("ProjectionCheckpoints.DeleteReturning: %w", err)
		}

		if len(legacy) == 0 {
			return nil
		}

		markers := make([]*models.BackfillMarker, 0, len(legacy))
		for _, row := range legacy {
			markers = append(markers, &models.BackfillMarker{
				Domain:     strings.TrimPrefix(row.Name, _legacyMarkerPrefix),
				ImportedAt: row.UpdatedAt,
			})
		}

		_, err = db.Context(ctx).BackfillMarkers.InsertMany(ctx, markers,
			ant.WithConflict(ant.OnConflict(&models.BackfillMarkers.Domain).DoNothing()))
		if err != nil {
			return fmt.Errorf("BackfillMarkers.InsertMany: %w", err)
		}

		return nil
	})
}

func backfill(ctx context.Context, db *antdb.DB, store repo.EventStore, imp Importer) error {
	if err := lock(ctx, db.Context(ctx)); err != nil {
		return err
	}

	done, err := db.Context(ctx).BackfillMarkers.
		Where(ant.Eq(&models.BackfillMarkers.Domain, imp.Domain())).
		Exists(ctx)
	if err != nil {
		return fmt.Errorf("BackfillMarkers.Exists: %w", err)
	}

	if done {
		return nil
	}

	imports, err := imp.Import(ctx)
	if err != nil {
		return err
	}

	for i := range imports {
		if err := save(ctx, db, store, &imports[i]); err != nil {
			return err
		}
	}

	if err = db.Context(ctx).BackfillMarkers.Insert(ctx, &models.BackfillMarker{Domain: imp.Domain()}); err != nil {
		return fmt.Errorf("BackfillMarkers.Insert: %w", err)
	}

	return nil
}

// save saves im unless its stream exists already. It checks first rather than relying on the
// store's version check, so a stream that exists never makes a statement fail inside the backfill's
// transaction.
func save(ctx context.Context, db *antdb.DB, store repo.EventStore, im *Import) error {
	version, err := streamVersion(ctx, db.Context(ctx), im.Aggregate.StreamID())
	if err != nil {
		return err
	}

	if version > 0 {
		return nil
	}

	if _, err = store.Save(ctx, im.Aggregate, im.Claims...); err != nil {
		return fmt.Errorf("import %s: %w", im.Aggregate.StreamID(), err)
	}

	return nil
}

// RequireImported fails with ErrImportPending, naming them, while any of importers has not run.
// Once it passes it keeps passing: a marker is written with its import and never removed.
func RequireImported(ctx context.Context, db *antdb.DB, importers ...Importer) error {
	if len(importers) == 0 {
		return nil
	}

	domains := make([]string, len(importers))
	for i, imp := range importers {
		domains[i] = imp.Domain()
	}

	rows, err := db.Context(ctx).BackfillMarkers.
		Where(ant.In(&models.BackfillMarkers.Domain, domains...)).
		All(ctx)
	if err != nil {
		return fmt.Errorf("eventstore - RequireImported - BackfillMarkers.All: %w", err)
	}

	imported := make([]string, 0, len(rows))
	for _, row := range rows {
		imported = append(imported, row.Domain)
	}

	pending := slices.DeleteFunc(domains, func(d string) bool { return slices.Contains(imported, d) })
	if len(pending) > 0 {
		return fmt.Errorf("%w: %s; start the app once to import", ErrImportPending, strings.Join(pending, ", "))
	}

	return nil
}
