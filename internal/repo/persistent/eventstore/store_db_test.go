package eventstore_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/eventcodec"
	"github.com/m7medvision/go-clean-template/internal/repo/eventstoretest"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/dbtest"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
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
	require.NoError(t, eventstore.EnsureLock(context.Background(), db))
	dbtest.Hold(t, db)

	return db
}

func newStore(db *antdb.DB) repo.EventStore {
	return eventstore.New(db, eventcodec.New(eventstoretest.Events()), eventstoretest.SnapshotEvery)
}

func TestThePostgresStorePassesTheEventStoreSuite(t *testing.T) { //nolint:paralleltest // one database, and the append lock is global
	db := openDB(t)

	eventstoretest.Run(t, func(*testing.T) repo.EventStore { return newStore(db) })
}

func TestARolledBackAppendWritesNoOutboxRow(t *testing.T) { //nolint:paralleltest // one database, and the append lock is global
	ctx := context.Background()
	db := openDB(t)
	store := newStore(db)

	before, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)

	err = db.InTx(ctx, func(ctx context.Context) error {
		_, err := store.Save(ctx, eventstoretest.NewNote(uuid.NewString(), "gone"))
		require.NoError(t, err)

		return errRollback
	})
	require.ErrorIs(t, err, errRollback)

	after, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestACommittedAppendWritesOneOutboxRow(t *testing.T) { //nolint:paralleltest // one database, and the append lock is global
	ctx := context.Background()
	db := openDB(t)
	store := newStore(db)

	before, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)

	_, err = store.Save(ctx, eventstoretest.NewNote(uuid.NewString(), "kept"))
	require.NoError(t, err)

	after, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, before+1, after)
}

func TestAnAppendWithoutTheLockRowWritesNothing(t *testing.T) { //nolint:paralleltest // one database, and the append lock is global
	ctx := context.Background()
	db := openDB(t)
	store := newStore(db)
	note := eventstoretest.NewNote(uuid.NewString(), "refused")

	err := db.InTx(ctx, func(ctx context.Context) error {
		_, err := db.Context(ctx).EventStoreLocks.
			Where(ant.Eq(&models.EventStoreLocks.ID, int32(1))).
			Delete(ctx)
		require.NoError(t, err)

		_, err = store.Save(ctx, note)
		require.ErrorIs(t, err, eventstore.ErrLockMissing)

		return errRollback
	})
	require.ErrorIs(t, err, errRollback)
	require.ErrorIs(t, store.Load(ctx, note.StreamID(), &eventstoretest.Note{}), entity.ErrStreamNotFound)
}

// The second writer blocks on the lock row until the first commits, so a reader that tails by
// position cannot pass the first write.
func TestALateCommitIsStillReadInOrder(t *testing.T) { //nolint:paralleltest // one database, and the append lock is global
	ctx := context.Background()
	db := openDB(t)
	store := newStore(db)
	run := uuid.NewString()

	var slowPos, fastPos int64

	saved, release := make(chan struct{}), make(chan struct{})
	slowDone := make(chan error, 1)

	go func() {
		slowDone <- db.InTx(ctx, func(ctx context.Context) error {
			var err error
			if slowPos, err = store.Save(ctx, eventstoretest.NewNote(run+"-slow", "slow")); err != nil {
				return err
			}

			close(saved)
			<-release

			return nil
		})
	}()

	<-saved

	// The second append blocks on the lock row. A deadline is how the test sees the wait: the
	// statement does not finish until the holder commits, and canceling it rolls the attempt back.
	fastCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	fastDone := make(chan error, 1)

	go func() {
		_, err := store.Save(fastCtx, eventstoretest.NewNote(run+"-fast", "fast"))

		fastDone <- err
	}()

	var blocked error

	select {
	case blocked = <-fastDone:
		if !errors.Is(blocked, context.DeadlineExceeded) {
			require.NoError(t, blocked)
			t.Fatal("the second writer committed while the first still held the append lock")
		}
	case <-fastCtx.Done():
		blocked = <-fastDone
		require.ErrorIs(t, blocked, context.DeadlineExceeded)
	}

	visible, err := db.Context(ctx).Events.
		Where(ant.Like(&models.Events.StreamID, `\_note-`+run+`-%`)).
		Count(ctx)
	require.NoError(t, err)
	assert.Zero(t, visible, "nothing from this run is visible until the lock holder commits")

	close(release)
	require.NoError(t, <-slowDone)

	fastPos, err = store.Save(ctx, eventstoretest.NewNote(run+"-fast", "fast"))
	require.NoError(t, err)
	assert.Less(t, slowPos, fastPos)
}

var errRollback = errors.New("roll back")
