package app

import (
	"context"
	"fmt"

	"github.com/m7medvision/go-clean-template/config"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	persistUserRepo "github.com/m7medvision/go-clean-template/internal/repo/persistent/user"
	"github.com/m7medvision/go-clean-template/internal/seed"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/m7medvision/go-clean-template/pkg/jwt"
)

// Seed applies the schema, imports what predates event sourcing, and runs seeders against the buses
// the app's handlers are on. The projectors run beside them, so a write is readable before the next
// one is built; no event handler runs, so nothing a seeder writes is emailed or analyzed. It
// refuses to start without the settings the handlers need, as Run does.
func Seed(ctx context.Context, cfg *config.Config, seeders []seed.Seeder) error {
	if _, err := appSettings(cfg); err != nil {
		return fmt.Errorf("app - Seed: %w", err)
	}

	b, err := newBootstrap(ctx, cfg, cfg.App.Name+"-seed")
	if err != nil {
		return fmt.Errorf("app - Seed: %w", err)
	}
	defer b.close(ctx)

	stores, err := openStores(ctx, cfg, b.l)
	if err != nil {
		return fmt.Errorf("app - Seed: %w", err)
	}
	defer stores.close(ctx)

	if err = migrateSchema(ctx, b.l, cfg.PG.URL); err != nil {
		return fmt.Errorf("app - Seed - migrateSchema: %w", err)
	}

	store := newEventStore(b.db, cfg.CQRS.SnapshotEvery)
	if err = eventstore.Backfill(ctx, b.db, store, importers(b.db)...); err != nil {
		return fmt.Errorf("app - Seed - eventstore.Backfill: %w", err)
	}

	ps, err := prepareProjectors(ctx, b.db)
	if err != nil {
		return fmt.Errorf("app - Seed: %w", err)
	}

	// No Limit step: seeding is not a sign-in attempt, and needs no Valkey counter.
	buses := newBuses(b.db, ps, cfg.CQRS.ConsistencyTimeout, b.metrics, b.l)
	d := &deps{
		cfg: cfg, pg: b.pg, db: b.db, store: store, l: b.l,
		tokens: jwt.New(cfg.JWT.Secret, cfg.JWT.TokenExpiry),
		valkey: stores.valkey, mongo: stores.mongo, flags: stores.flags,
	}

	if err = registerHandlers(d, buses); err != nil {
		return fmt.Errorf("app - Seed - registerHandlers: %w", err)
	}

	runner := projection.New(b.l, projection.NewStore(b.db, eventstore.NewReader(b.db, newCodec())),
		cfg.CQRS.ProjectionPollInterval, cfg.CQRS.ProjectionBatchSize, subscribersOf(ps)...)

	runCtx, stopRunner := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		if runErr := runner.Run(runCtx); runErr != nil {
			b.l.ErrorContext(ctx, "app - Seed - runner.Run", "error", runErr)
		}
	}()

	env := seed.Env{Buses: buses, Users: persistUserRepo.NewReadModel(b.db), Logger: b.l}
	err = seed.Run(ctx, env, seeders)

	stopRunner()
	<-done

	return err
}

// prepareProjectors checks the projectors and creates the lock row each one takes while it runs.
func prepareProjectors(ctx context.Context, db *antdb.DB) ([]projection.Projector, error) {
	ps := projectors(db)
	if err := projection.Check(ps, nil, entity.EventTypes()); err != nil {
		return nil, err
	}

	if err := projection.EnsureSubscriberLocks(ctx, db, subscriberNames(subscribersOf(ps))); err != nil {
		return nil, err
	}

	return ps, nil
}
