package eventstore_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/eventcodec"
	"github.com/m7medvision/go-clean-template/internal/repo/eventstoretest"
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

	raw, err := sql.Open("pgx", os.Getenv("PG_URL"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })

	var slowPos, fastPos int64

	saved, release := make(chan struct{}), make(chan struct{})
	slowDone, fastDone := make(chan error, 1), make(chan error, 1)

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

	go func() {
		position, err := store.Save(ctx, eventstoretest.NewNote(run+"-fast", "fast"))
		fastPos = position

		fastDone <- err
	}()

	require.Eventually(t, func() bool { return waitingForTheLockRow(ctx, raw) },
		10*time.Second, 10*time.Millisecond, "the second writer did not wait for the append lock")

	select {
	case err := <-fastDone:
		require.NoError(t, err)
		t.Fatal("the second writer committed while the first still held the append lock")
	default:
	}

	var visible int

	err = raw.QueryRowContext(ctx,
		`SELECT count(*) FROM events WHERE stream_id LIKE $1`, `\_note-`+run+`-%`).Scan(&visible)
	require.NoError(t, err)
	assert.Zero(t, visible, "nothing from this run is visible until the lock holder commits")

	close(release)
	require.NoError(t, <-slowDone)
	require.NoError(t, <-fastDone)
	assert.Less(t, slowPos, fastPos)
}

func waitingForTheLockRow(ctx context.Context, db *sql.DB) bool {
	var waiting bool

	// FOR UPDATE waits on the holder's transaction. That session also has the tuple lock on
	// event_store_locks, which is what ties the wait to the append row.
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM pg_locks AS waiting
			JOIN pg_locks AS tuple
				ON tuple.pid = waiting.pid
				AND tuple.locktype = 'tuple'
				AND tuple.relation = 'event_store_locks'::regclass
			WHERE waiting.locktype = 'transactionid' AND NOT waiting.granted
		)`).Scan(&waiting)

	return err == nil && waiting
}

var errRollback = errors.New("roll back")
