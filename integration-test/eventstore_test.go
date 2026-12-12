package integration_test

import (
	"context"
	"encoding/json"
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
	"github.com/m7medvision/go-clean-template/pkg/postgres"
	"github.com/skudra-go/ant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	storePoolSize = 10
	// connectWait bounds how long a test waits for the stack's database, which is up by then.
	connectWait = 30 * time.Second

	lockWait = 10 * time.Second
	lockPoll = 10 * time.Millisecond
)

var errRollBack = errors.New("roll back")

// newPostgres connects to the stack's database with room for concurrent transactions.
func newPostgres(t *testing.T) *postgres.Postgres {
	t.Helper()

	pgURL := os.Getenv("PG_URL")
	require.NotEmpty(t, pgURL, "PG_URL is not set")

	ctx, cancel := context.WithTimeout(t.Context(), connectWait)
	defer cancel()

	pg, err := postgres.New(ctx, pgURL, storePoolSize)
	require.NoError(t, err)
	t.Cleanup(pg.Close)

	return pg
}

// newAnt connects to the stack's database the way the app does, on ant.
func newAnt(t *testing.T) *antdb.DB {
	t.Helper()

	pgURL := os.Getenv("PG_URL")
	require.NotEmpty(t, pgURL, "PG_URL is not set")

	ctx, cancel := context.WithTimeout(t.Context(), connectWait)
	defer cancel()

	db, err := antdb.Open(ctx, pgURL, storePoolSize)
	require.NoError(t, err)
	t.Cleanup(db.Close)

	return db
}

func newSuiteStore(t *testing.T, db *antdb.DB) repo.EventStore {
	t.Helper()

	require.NoError(t, eventstore.EnsureLock(context.Background(), db))

	return eventstore.New(db, eventcodec.New(eventstoretest.Events()), eventstoretest.SnapshotEvery)
}

func TestPostgresEventStorePassesTheEventStoreSuite(t *testing.T) {
	db := newAnt(t)

	eventstoretest.Run(t, func(*testing.T) repo.EventStore { return newSuiteStore(t, db) })
}

func TestSaveJoinsTheTransactionTheContextCarries(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)
	store := newSuiteStore(t, db)
	n := eventstoretest.NewNote(uuid.NewString(), "never kept")

	err := db.InTx(ctx, func(ctx context.Context) error {
		_, err := store.Save(ctx, n)
		require.NoError(t, err)

		return errRollBack
	})

	require.ErrorIs(t, err, errRollBack)
	require.ErrorIs(t, store.Load(ctx, n.StreamID(), &eventstoretest.Note{}), entity.ErrStreamNotFound)
}

func TestSaveStampsTheContextsMetadata(t *testing.T) {
	ctx := entity.ContextWithMetadata(context.Background(), entity.Metadata{UserID: "u-1", CausationID: "command Test"})
	db := newAnt(t)
	n := eventstoretest.NewNote(uuid.NewString(), "stamped")

	_, err := newSuiteStore(t, db).Save(ctx, n)
	require.NoError(t, err)

	row, err := db.Context(ctx).Events.Where(ant.Eq(&models.Events.StreamID, n.StreamID())).First(ctx)
	require.NoError(t, err)

	raw := row.Metadata

	var md entity.Metadata
	require.NoError(t, json.Unmarshal(raw, &md))
	assert.Equal(t, "u-1", md.UserID)
	assert.Equal(t, "command Test", md.CausationID)
}

// tailer reads the positions of one run's scratch streams in order, the way the projection
// runner reads the store: always after the last position it has seen.
type tailer struct {
	pg      *postgres.Postgres
	pattern string
	cursor  int64
	seen    map[int64]bool
}

func (tl *tailer) read(ctx context.Context, t *testing.T) {
	t.Helper()

	rows, err := tl.pg.Executor(ctx).Query(ctx,
		"SELECT position FROM events WHERE stream_id LIKE $1 AND position > $2 ORDER BY position", tl.pattern, tl.cursor)
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var p int64
		require.NoError(t, rows.Scan(&p))

		tl.seen[p] = true
		tl.cursor = p
	}

	require.NoError(t, rows.Err())
}

// waitingForTheAppendLock reports whether a session waits for the append lock row: during the
// ordering test, only its second writer can, behind the first one's hold on that row.
func waitingForTheAppendLock(ctx context.Context, pg *postgres.Postgres) bool {
	var waiting bool

	// FOR UPDATE waits on the holder's transaction. That session also has the tuple lock on
	// event_store_locks, which is what ties the wait to the append row.
	err := pg.Executor(ctx).QueryRow(ctx, `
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

// A reader that tails the store by position must never pass a position that commits later. A
// slow writer appends inside an open transaction and waits; a second writer appends meanwhile; the
// reader reads; then the slow writer commits. Without the append lock the second writer commits a
// higher position first, the reader moves past the slow one's lower position, and never reads it.
func TestAWriteCommittedLateIsStillReadInOrder(t *testing.T) {
	ctx := context.Background()
	pg := newPostgres(t)
	db := newAnt(t)
	store := newSuiteStore(t, db)
	run := uuid.NewString()
	tl := &tailer{pg: pg, pattern: `\_note-` + run + `-%`, seen: map[int64]bool{}}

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

	// Read only once the fast writer has either committed (which the append lock forbids) or is
	// waiting for the lock, so the read cannot come before it and pass by chance.
	require.Eventually(t, func() bool {
		select {
		case err := <-fastDone:
			fastDone <- err

			return true
		default:
			return waitingForTheAppendLock(ctx, pg)
		}
	}, lockWait, lockPoll, "the second writer neither committed nor waited for the append lock")

	tl.read(ctx, t)
	close(release)
	require.NoError(t, <-slowDone)
	require.NoError(t, <-fastDone)
	tl.read(ctx, t)

	assert.True(t, tl.seen[slowPos], "the slow write at %d was passed by the reader", slowPos)
	assert.True(t, tl.seen[fastPos])
	assert.Less(t, slowPos, fastPos)
}

// A committed append writes one outbox row in the same transaction, and a rolled-back one writes none.
func TestACommittedAppendWritesOneOutboxRow(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)
	store := newSuiteStore(t, db)

	before, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)

	err = db.InTx(ctx, func(ctx context.Context) error {
		tx := db.Context(ctx)

		_, err := tx.EventStoreLocks.OrderBy(&models.EventStoreLocks.ID).ForUpdate().First(ctx)
		require.NoError(t, err)

		held, err := tx.Outboxes.Count(ctx)
		require.NoError(t, err)

		_, err = store.Save(ctx, eventstoretest.NewNote(uuid.NewString(), "wakes"))
		require.NoError(t, err)

		after, err := tx.Outboxes.Count(ctx)
		require.NoError(t, err)
		assert.Equal(t, held+1, after)

		return errRollBack
	})
	require.ErrorIs(t, err, errRollBack)

	after, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, before, after, "a rolled-back append leaves no outbox row")

	_, err = store.Save(ctx, eventstoretest.NewNote(uuid.NewString(), "kept"))
	require.NoError(t, err)

	kept, err := db.Context(ctx).Outboxes.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, before+1, kept)
}
