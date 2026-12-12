package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/m7medvision/go-clean-template/config"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/m7medvision/go-clean-template/pkg/broker"
	"golang.org/x/sync/errgroup"
)

// ErrNoNATSURL is a worker started without NATS_URL: its queue is NATS JetStream.
var ErrNoNATSURL = errors.New("app: NATS_URL is not set")

// RunWorker runs every module's projectors and event handlers, and consumes the topics the modules
// register on NATS, until ctx ends. It returns once both have stopped and the pool is closed. It
// installs only what its topics send to, so the sign-in settings the app needs do not stop it. It
// does not apply the schema; the app does.
func RunWorker(ctx context.Context, cfg *config.Config) error {
	if cfg.NATS.URL == "" {
		return ErrNoNATSURL
	}

	b, err := newBootstrap(ctx, cfg, cfg.App.Name+"-worker")
	if err != nil {
		return fmt.Errorf("app - RunWorker: %w", err)
	}
	defer b.close(ctx)

	br, err := broker.New(cfg.NATS.URL, broker.Settings(cfg.Worker), b.l)
	if err != nil {
		return fmt.Errorf("app - RunWorker - broker.New: %w", err)
	}
	defer br.Close()

	sinks := analyticsSinks(cfg.Analytics)
	d := &deps{cfg: cfg, pg: b.pg, db: b.db, l: b.l, broker: br, sinks: sinks, analytics: newAnalytics(br, sinks)}

	runner, store, names, err := newRunner(d)
	if err != nil {
		return fmt.Errorf("app - RunWorker - newRunner: %w", err)
	}

	if err = projection.EnsureSubscriberLocks(ctx, d.db, names); err != nil {
		return fmt.Errorf("app - RunWorker: %w", err)
	}

	buses := newBuses(b.db, projectors(b.db), cfg.CQRS.ConsistencyTimeout, b.metrics, b.l)

	if err = registerQueues(d, buses, br); err != nil {
		return fmt.Errorf("app - RunWorker - registerQueues: %w", err)
	}

	br.Handle(projection.WakeTopic, func(context.Context, []byte) error {
		store.Wake()

		return nil
	})

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return br.Run(ctx) })
	g.Go(func() error { return runner.Run(ctx) })
	g.Go(func() error { return projection.Relay(ctx, d.db, br, b.l) })

	if err = g.Wait(); err != nil {
		return fmt.Errorf("app - RunWorker: %w", err)
	}

	return nil
}

func newRunner(d *deps) (*projection.Runner, *projection.DBStore, []string, error) {
	ps, handlers := projectors(d.db), eventHandlers(d)
	if err := projection.Check(ps, handlers, entity.EventTypes()); err != nil {
		return nil, nil, nil, err
	}

	subs := append(subscribersOf(ps), handlers...)
	store := projection.NewStore(d.db, eventstore.NewReader(d.db, newCodec()))

	return projection.New(d.l, store, d.cfg.CQRS.ProjectionPollInterval, d.cfg.CQRS.ProjectionBatchSize, subs...),
		store, subscriberNames(subs), nil
}

func subscriberNames(subs []repo.Subscriber) []string {
	names := make([]string, len(subs))
	for i, s := range subs {
		names[i] = s.Name()
	}

	return names
}

// subscribersOf is the projectors as the runner's subscribers.
func subscribersOf(ps []projection.Projector) []repo.Subscriber {
	subs := make([]repo.Subscriber, 0, len(ps))
	for _, p := range ps {
		subs = append(subs, p)
	}

	return subs
}

// RebuildProjection empties the read model of the projector called name and resets its checkpoint,
// for the worker that runs it to replay every event into it (make projection-rebuild).
func RebuildProjection(ctx context.Context, cfg *config.Config, name string) error {
	db, err := antdb.Open(ctx, cfg.PG.URL, cfg.PG.PoolMax)
	if err != nil {
		return fmt.Errorf("app - RebuildProjection - antdb.Open: %w", err)
	}
	defer db.Close()

	if err = projection.Rebuild(ctx, db, name, projectors(db), importers(db)); err != nil {
		return fmt.Errorf("app - RebuildProjection: %w", err)
	}

	return nil
}
