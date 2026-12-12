package projection_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	"github.com/m7medvision/go-clean-template/internal/repo/eventcodec"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/dbtest"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openDB(t *testing.T) *antdb.DB {
	t.Helper()

	url := os.Getenv("PG_URL")
	if url == "" {
		t.Skip("PG_URL is not set")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	db, err := antdb.Open(ctx, url, 10)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	dbtest.Hold(t, db)

	return db
}

func newStore(db *antdb.DB) *projection.DBStore {
	return projection.NewStore(db, eventstore.NewReader(db, eventcodec.New(catalog.EventTypes())))
}

func TestACheckpointAdvancesOnlyFromThePositionItWasReadAt(t *testing.T) { //nolint:paralleltest // one database
	ctx := context.Background()
	db := openDB(t)
	store := newStore(db)
	name := "cas-" + uuid.NewString()

	t.Cleanup(func() { deleteCheckpoint(t, db, name) })

	require.NoError(t, store.EnsureCheckpoint(ctx, name))

	moved, err := store.AdvanceCheckpoint(ctx, name, 0, 3)
	require.NoError(t, err)
	assert.True(t, moved)

	moved, err = store.AdvanceCheckpoint(ctx, name, 0, 4)
	require.NoError(t, err)
	assert.False(t, moved, "a reset, or a move, from another position changes nothing")

	position, err := store.Checkpoint(ctx, name)
	require.NoError(t, err)
	assert.Equal(t, int64(3), position)

	_, err = db.Context(ctx).ProjectionCheckpoints.
		Where(ant.Eq(&models.ProjectionCheckpoints.Name, name)).
		Update(ctx,
			ant.Set(&models.ProjectionCheckpoints.Position, int64(0)),
			ant.Set(&models.ProjectionCheckpoints.UpdatedAt, time.Now().UTC()),
		)
	require.NoError(t, err)

	moved, err = store.AdvanceCheckpoint(ctx, name, 3, 4)
	require.NoError(t, err)
	assert.False(t, moved, "a checkpoint reset to 0 is not advanced from 3")
}

func TestAMissingSubscriberLockIsAnError(t *testing.T) { //nolint:paralleltest // one database
	db := openDB(t)
	store := newStore(db)

	locked, err := store.TryLock(context.Background(), "missing-"+uuid.NewString())

	require.ErrorIs(t, err, projection.ErrLockMissing)
	assert.False(t, locked)
}

func TestAHeldSubscriberLockIsBusy(t *testing.T) { //nolint:paralleltest // one database
	ctx := context.Background()
	db := openDB(t)
	store := newStore(db)
	name := "busy-" + uuid.NewString()

	require.NoError(t, projection.EnsureSubscriberLocks(ctx, db, []string{name}))
	t.Cleanup(func() {
		_, err := db.Context(context.Background()).SubscriberLocks.
			Where(ant.Eq(&models.SubscriberLocks.Name, name)).
			Delete(context.Background())
		assert.NoError(t, err)
	})

	started := make(chan struct{})
	release := make(chan struct{})

	go func() {
		err := db.InTx(context.Background(), func(ctx context.Context) error {
			locked, err := store.TryLock(ctx, name)
			assert.NoError(t, err)
			assert.True(t, locked)

			close(started)
			<-release

			return nil
		})
		assert.NoError(t, err)
	}()

	<-started

	err := db.InTx(ctx, func(ctx context.Context) error {
		locked, err := store.TryLock(ctx, name)
		assert.False(t, locked)

		return err
	})

	close(release)
	require.ErrorIs(t, err, projection.ErrBusy)
}

func TestARelayDeletesTheRowItPublishes(t *testing.T) { //nolint:paralleltest // one database
	ctx := context.Background()
	db := openDB(t)

	require.NoError(t, db.Context(ctx).Outboxes.Insert(ctx, &models.Outbox{}))

	pub := &recordingPublisher{}
	relayCtx, cancel := context.WithCancel(ctx)
	l := slog.New(slog.DiscardHandler)

	var wg sync.WaitGroup

	wg.Add(1)

	go func() {
		defer wg.Done()

		assert.NoError(t, projection.Relay(relayCtx, db, pub, l))
	}()

	require.Eventually(t, func() bool {
		n, err := db.Context(ctx).Outboxes.Count(ctx)

		return err == nil && n == 0 && pub.count() > 0 && pub.count() == pub.unique()
	}, time.Second, 10*time.Millisecond)

	cancel()
	wg.Wait()
}

func TestTwoClaimsDoNotTakeTheSameOutboxRow(t *testing.T) { //nolint:paralleltest // one database
	ctx := context.Background()
	db := openDB(t)

	for range 2 {
		require.NoError(t, db.Context(ctx).Outboxes.Insert(ctx, &models.Outbox{}))
	}

	t.Cleanup(func() {
		_, err := db.Context(context.Background()).Outboxes.Unfiltered().Delete(context.Background())
		assert.NoError(t, err)
	})

	firstHeld := make(chan int64, 1)
	release := make(chan struct{})

	go func() {
		err := db.InTx(context.Background(), func(txCtx context.Context) error {
			rows, err := db.Context(txCtx).Outboxes.OrderBy(&models.Outboxes.ID).Limit(1).ForUpdate().SkipLocked().All(txCtx)
			if err != nil {
				return err
			}

			if len(rows) != 1 {
				return errClaim
			}

			firstHeld <- rows[0].ID

			<-release

			return nil
		})
		assert.NoError(t, err)
	}()

	var first int64

	select {
	case first = <-firstHeld:
	case <-time.After(time.Second):
		t.Fatal("the first claim did not take a row")
	}

	var second int64

	err := db.InTx(ctx, func(txCtx context.Context) error {
		rows, err := db.Context(txCtx).Outboxes.OrderBy(&models.Outboxes.ID).Limit(1).ForUpdate().SkipLocked().All(txCtx)
		if err != nil {
			return err
		}

		if len(rows) != 1 {
			return errClaim
		}

		second = rows[0].ID

		return nil
	})

	close(release)
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
}

func TestARelayOutageLeavesTheOutboxRow(t *testing.T) { //nolint:paralleltest // one database
	ctx := context.Background()
	db := openDB(t)

	require.NoError(t, db.Context(ctx).Outboxes.Insert(ctx, &models.Outbox{}))

	before, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)

	relayCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()

	require.NoError(t, projection.Relay(relayCtx, db, failingPublisher{}, slog.New(slog.DiscardHandler)))

	after, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

type recordingPublisher struct {
	mu    sync.Mutex
	ids   map[string]int
	delay time.Duration
}

func (p *recordingPublisher) Publish(_ context.Context, _, id string, _ []byte) error {
	if p.delay > 0 {
		time.Sleep(p.delay)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ids == nil {
		p.ids = map[string]int{}
	}

	p.ids[id]++

	return nil
}

func (p *recordingPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	n := 0
	for _, c := range p.ids {
		n += c
	}

	return n
}

func (p *recordingPublisher) unique() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return len(p.ids)
}

type failingPublisher struct{}

func (failingPublisher) Publish(context.Context, string, string, []byte) error {
	return errPublish
}

var (
	errPublish = errors.New("broker unreachable")
	errClaim   = errors.New("the claim took no row")
)

func deleteCheckpoint(t *testing.T, db *antdb.DB, name string) {
	t.Helper()

	_, err := db.Context(context.Background()).ProjectionCheckpoints.
		Where(ant.Eq(&models.ProjectionCheckpoints.Name, name)).
		Delete(context.Background())
	assert.NoError(t, err)
}
