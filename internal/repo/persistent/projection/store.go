package projection

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// _lockNotAvailable is the SQLSTATE of a row lock taken with NOWAIT that another transaction holds.
const _lockNotAvailable = "55P03"

// ErrLockMissing is a subscriber whose lock row was never created. It is not "busy": a busy
// subscriber is one whose row another runner holds.
var ErrLockMissing = errors.New("projection: subscriber lock row is missing")

// DBStore is the runner's Store on the application's database. Wake-ups arrive through Wake, which
// the worker calls when the outbox relay's message is delivered. Notifications is closed when ctx
// ends. With no Wake, the runner polls.
type DBStore struct {
	db     *antdb.DB
	reader *eventstore.Reader
	wake   chan struct{}
}

var _ Store = (*DBStore)(nil)

func NewStore(db *antdb.DB, reader *eventstore.Reader) *DBStore {
	return &DBStore{db: db, reader: reader, wake: make(chan struct{}, 1)}
}

// Wake tells the runner that events may have been appended. A wake that arrives while one is
// already waiting is dropped: the runner reads everything past its checkpoint.
func (s *DBStore) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *DBStore) ReadAll(ctx context.Context, after int64, limit int) ([]entity.RecordedEvent, error) {
	return s.reader.ReadAll(ctx, after, limit)
}

func (s *DBStore) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return s.db.InTx(ctx, fn)
}

// EnsureCheckpoint creates name's checkpoint at 0 if it has none.
func (s *DBStore) EnsureCheckpoint(ctx context.Context, name string) error {
	_, err := s.db.Context(ctx).ProjectionCheckpoints.Upsert(ctx,
		&models.ProjectionCheckpoint{Name: name},
		ant.OnConflict(&models.ProjectionCheckpoints.Name).DoNothing())
	if err != nil {
		return fmt.Errorf("projection - EnsureCheckpoint %s: %w", name, err)
	}

	return nil
}

// EnsureCheckpointAtHead creates name's checkpoint at the store's last event if it has none.
func (s *DBStore) EnsureCheckpointAtHead(ctx context.Context, name string) error {
	head, err := ant.MaxOf(ctx, s.db.Context(ctx).Events.Query(), &models.Events.Position)
	if err != nil {
		return fmt.Errorf("projection - EnsureCheckpointAtHead %s: %w", name, err)
	}

	_, err = s.db.Context(ctx).ProjectionCheckpoints.Upsert(ctx,
		&models.ProjectionCheckpoint{Name: name, Position: head},
		ant.OnConflict(&models.ProjectionCheckpoints.Name).DoNothing())
	if err != nil {
		return fmt.Errorf("projection - EnsureCheckpointAtHead %s: %w", name, err)
	}

	return nil
}

func (s *DBStore) Checkpoint(ctx context.Context, name string) (int64, error) {
	row, err := s.db.Context(ctx).ProjectionCheckpoints.
		Where(ant.Eq(&models.ProjectionCheckpoints.Name, name)).
		First(ctx)
	if err != nil {
		return 0, fmt.Errorf("projection - Checkpoint %s: %w", name, err)
	}

	return row.Position, nil
}

// TryLock takes name's lock until the context's transaction ends. ErrBusy means another runner
// holds it, and that error has aborted the transaction. A missing row is ErrLockMissing.
func (s *DBStore) TryLock(ctx context.Context, name string) (bool, error) {
	_, err := s.db.Context(ctx).SubscriberLocks.
		Where(ant.Eq(&models.SubscriberLocks.Name, name)).
		ForUpdate().NoWait().
		First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return false, fmt.Errorf("%w: %s", ErrLockMissing, name)
	}

	if ant.SQLState(err) == _lockNotAvailable {
		return false, ErrBusy
	}

	if err != nil {
		return false, fmt.Errorf("projection - TryLock %s: %w", name, err)
	}

	return true, nil
}

// AdvanceCheckpoint moves name from `from` to `to` in the context's transaction.
func (s *DBStore) AdvanceCheckpoint(ctx context.Context, name string, from, to int64) (bool, error) {
	n, err := s.db.Context(ctx).ProjectionCheckpoints.
		Where(
			ant.Eq(&models.ProjectionCheckpoints.Name, name),
			ant.Eq(&models.ProjectionCheckpoints.Position, from),
		).
		Update(ctx,
			ant.Set(&models.ProjectionCheckpoints.Position, to),
			ant.Set(&models.ProjectionCheckpoints.UpdatedAt, time.Now().UTC()),
		)
	if err != nil {
		return false, fmt.Errorf("projection - AdvanceCheckpoint %s: %w", name, err)
	}

	return n == 1, nil
}

// Notifications receives a value when Wake is called, until ctx ends, and is then closed.
func (s *DBStore) Notifications(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)

	go func() {
		defer close(out)

		for {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()

	return out
}

// EnsureSubscriberLocks creates one lock row per name that does not have one yet.
func EnsureSubscriberLocks(ctx context.Context, db *antdb.DB, names []string) error {
	for _, name := range names {
		_, err := db.Context(ctx).SubscriberLocks.Upsert(ctx,
			&models.SubscriberLock{Name: name},
			ant.OnConflict(&models.SubscriberLocks.Name).DoNothing())
		if err != nil {
			return fmt.Errorf("projection - EnsureSubscriberLocks %s: %w", name, err)
		}
	}

	return nil
}
