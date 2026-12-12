package eventstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/eventcodec"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// _lockID is the row of event_store_locks every append holds until it commits.
const _lockID int32 = 1

// ErrLockMissing is an append that found no lock row: the store was not prepared, or its row was
// deleted. Nothing is written, so the caller may retry once EnsureLock has run.
var ErrLockMissing = errors.New("eventstore: the append lock row is missing")

type Store struct {
	db            *antdb.DB
	codec         *eventcodec.Codec
	snapshotEvery int
}

// New returns the event store, encoding events with codec. It snapshots a stream each time it
// crosses a multiple of snapshotEvery events; below 1, never.
func New(db *antdb.DB, codec *eventcodec.Codec, snapshotEvery int) repo.EventStore {
	return &Store{db: db, codec: codec, snapshotEvery: snapshotEvery}
}

// EnsureLock creates the row every append locks, if it is not there. The application runs it once
// the schema is applied; an append that finds no row fails with ErrLockMissing rather than writing
// without the lock.
func EnsureLock(ctx context.Context, db *antdb.DB) error {
	_, err := db.Context(ctx).EventStoreLocks.Upsert(ctx,
		&models.EventStoreLock{ID: _lockID},
		ant.OnConflict(&models.EventStoreLocks.ID).DoNothing())
	if err != nil {
		return fmt.Errorf("eventstore - EnsureLock: %w", err)
	}

	return nil
}

// Save appends a's pending events and applies claims in one transaction, joining the context's.
func (s *Store) Save(ctx context.Context, a entity.Aggregate, claims ...entity.Claim) (int64, error) {
	if len(a.Pending()) == 0 && len(claims) == 0 {
		return 0, nil
	}

	var last int64

	err := s.db.InTx(ctx, func(ctx context.Context) error {
		db := s.db.Context(ctx)

		if err := lock(ctx, db); err != nil {
			return err
		}

		if err := checkVersion(ctx, db, a); err != nil {
			return err
		}

		if err := applyClaims(ctx, db, claims); err != nil {
			return err
		}

		var err error
		if last, err = s.append(ctx, db, a); err != nil {
			return err
		}

		return s.snapshotIfDue(ctx, db, a)
	})
	if err != nil {
		return 0, fmt.Errorf("EventStore - Save %s: %w", a.StreamID(), err)
	}

	entity.Saved(a)

	return last, nil
}

// lock serializes appends for the rest of the transaction, so positions commit in the order they
// are assigned and a reader that has passed a position never sees an earlier one commit later.
func lock(ctx context.Context, db *models.AppDB) error {
	_, err := db.EventStoreLocks.
		Where(ant.Eq(&models.EventStoreLocks.ID, _lockID)).
		ForUpdate().
		First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return ErrLockMissing
	}

	if err != nil {
		return fmt.Errorf("EventStoreLocks.First: %w", err)
	}

	return nil
}

// streamVersion is the version the stream is stored at, 0 when it has no events.
func streamVersion(ctx context.Context, db *models.AppDB, streamID string) (int, error) {
	row, err := db.Events.
		Where(ant.Eq(&models.Events.StreamID, streamID)).
		OrderByDesc(&models.Events.StreamVersion).
		First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("Events.First: %w", err)
	}

	return int(row.StreamVersion), nil
}

func checkVersion(ctx context.Context, db *models.AppDB, a entity.Aggregate) error {
	version, err := streamVersion(ctx, db, a.StreamID())
	if err != nil {
		return err
	}

	if version != a.Version() {
		return fmt.Errorf("loaded at version %d, stored at %d: %w", a.Version(), version, entity.ErrConcurrencyConflict)
	}

	return nil
}

// applyClaims reserves each claim's value for its owner, or frees it. Appends hold the store's lock,
// so no other writer is between the read and the write here.
func applyClaims(ctx context.Context, db *models.AppDB, claims []entity.Claim) error {
	for _, c := range claims {
		if c.Release {
			_, err := db.Claims.
				Where(
					ant.Eq(&models.Claims.Scope, c.Scope),
					ant.Eq(&models.Claims.Value, c.Value),
					ant.Eq(&models.Claims.OwnerID, c.Owner),
				).
				Delete(ctx)
			if err != nil {
				return fmt.Errorf("Claims.Delete: %w", err)
			}

			continue
		}

		claimed, err := claim(ctx, db, c)
		if err != nil {
			return err
		}

		if !claimed {
			return eventcodec.ClaimTaken(&c)
		}
	}

	return nil
}

// claim reports whether the value is the owner's: it inserts the claim when the value is new, keeps
// it when the owner holds it already, and leaves it alone for anyone else.
func claim(ctx context.Context, db *models.AppDB, c entity.Claim) (bool, error) {
	held, err := db.Claims.
		Where(ant.Eq(&models.Claims.Scope, c.Scope), ant.Eq(&models.Claims.Value, c.Value)).
		ForUpdate().
		First(ctx)
	if err != nil && !errors.Is(err, ant.ErrNotFound) {
		return false, fmt.Errorf("Claims.First: %w", err)
	}

	if errors.Is(err, ant.ErrNotFound) {
		if err = db.Claims.Insert(ctx, &models.Claim{Scope: c.Scope, Value: c.Value, OwnerID: c.Owner}); err != nil {
			return false, fmt.Errorf("Claims.Insert: %w", err)
		}

		return true, nil
	}

	return held.OwnerID == c.Owner, nil
}

func (s *Store) append(ctx context.Context, db *models.AppDB, a entity.Aggregate) (int64, error) {
	if len(a.Pending()) == 0 {
		return 0, nil
	}

	metadata, err := json.Marshal(eventcodec.Metadata(ctx))
	if err != nil {
		return 0, fmt.Errorf("json.Marshal metadata: %w", err)
	}

	var last int64

	for i, e := range a.Pending() {
		stored, err := s.codec.Encode(e)
		if err != nil {
			return 0, err
		}

		row := &models.Event{
			StreamID:      a.StreamID(),
			StreamVersion: toInt32(a.Version() + i + 1),
			Type:          stored.Type,
			SchemaVersion: toInt32(stored.SchemaVersion),
			Payload:       stored.Payload,
			Metadata:      metadata,
		}

		if err = db.Events.Insert(ctx, row); err != nil {
			if ant.IsUniqueViolation(err) {
				return 0, fmt.Errorf("Events.Insert: %w", entity.ErrConcurrencyConflict)
			}

			return 0, fmt.Errorf("Events.Insert: %w", err)
		}

		last = row.Position
	}

	// The wake-up commits with the events, so a relay finds it exactly when the events are there.
	if err = db.Outboxes.Insert(ctx, &models.Outbox{}); err != nil {
		return 0, fmt.Errorf("Outboxes.Insert: %w", err)
	}

	return last, nil
}

func (s *Store) snapshotIfDue(ctx context.Context, db *models.AppDB, a entity.Aggregate) error {
	sn, ok := a.(entity.Snapshotter)
	after := a.Version() + len(a.Pending())

	if !ok || !eventcodec.SnapshotDue(a.Version(), after, s.snapshotEvery) {
		return nil
	}

	payload, err := json.Marshal(sn.Snapshot())
	if err != nil {
		return fmt.Errorf("json.Marshal snapshot: %w", err)
	}

	_, err = db.Snapshots.Upsert(ctx, &models.Snapshot{
		StreamID:      a.StreamID(),
		StreamVersion: toInt32(after),
		SchemaVersion: toInt32(sn.SnapshotVersion()),
		Payload:       payload,
		TakenAt:       time.Now().UTC(),
	}, ant.OnConflict(&models.Snapshots.StreamID))
	if err != nil {
		return fmt.Errorf("Snapshots.Upsert: %w", err)
	}

	return nil
}

// Load replays streamID into a: its snapshot when a can use it, then the events after it.
func (s *Store) Load(ctx context.Context, streamID string, a entity.Aggregate) error {
	db := s.db.Context(ctx)

	from, err := restoreSnapshot(ctx, db, streamID, a)
	if err != nil {
		return fmt.Errorf("EventStore - Load %s: %w", streamID, err)
	}

	rows, err := db.Events.
		Where(
			ant.Eq(&models.Events.StreamID, streamID),
			ant.Gt(&models.Events.StreamVersion, toInt32(from)),
		).
		OrderBy(&models.Events.StreamVersion).
		All(ctx)
	if err != nil {
		return fmt.Errorf("EventStore - Load %s - Events.All: %w", streamID, err)
	}

	if from == 0 && len(rows) == 0 {
		return fmt.Errorf("EventStore - Load %s: %w", streamID, entity.ErrStreamNotFound)
	}

	events := make([]entity.Event, 0, len(rows))
	version := from

	for _, row := range rows {
		e, err := s.codec.Decode(eventcodec.Stored{Type: row.Type, SchemaVersion: int(row.SchemaVersion), Payload: row.Payload})
		if err != nil {
			return fmt.Errorf("EventStore - Load %s: %w", streamID, err)
		}

		events = append(events, e)
		version = int(row.StreamVersion)
	}

	entity.Replay(a, version, events...)

	return nil
}

func restoreSnapshot(ctx context.Context, db *models.AppDB, streamID string, a entity.Aggregate) (int, error) {
	sn, ok := a.(entity.Snapshotter)
	if !ok {
		return 0, nil
	}

	snap, err := db.Snapshots.Find(ctx, streamID)
	if errors.Is(err, ant.ErrNotFound) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("Snapshots.Find: %w", err)
	}

	if int(snap.SchemaVersion) != sn.SnapshotVersion() {
		return 0, nil
	}

	if err = sn.RestoreSnapshot(snap.Payload); err != nil {
		return 0, fmt.Errorf("RestoreSnapshot: %w", err)
	}

	return int(snap.StreamVersion), nil
}

func (s *Store) ClaimOwner(ctx context.Context, scope, value string) (string, error) {
	row, err := s.db.Context(ctx).Claims.
		Where(ant.Eq(&models.Claims.Scope, scope), ant.Eq(&models.Claims.Value, value)).
		First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return "", fmt.Errorf("EventStore - ClaimOwner %s %q: %w", scope, value, entity.ErrClaimNotFound)
	}

	if err != nil {
		return "", fmt.Errorf("EventStore - ClaimOwner - Claims.First: %w", err)
	}

	return row.OwnerID, nil
}

// toInt32 clamps v to the int32 range the stream version and schema version columns hold.
func toInt32(v int) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}

	return int32(v) //nolint:gosec // clamped above; versions are never negative
}
