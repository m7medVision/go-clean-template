// Package dbtest is shared by the database tests that cannot run beside each other.
package dbtest

import (
	"context"
	"testing"

	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
	"github.com/stretchr/testify/require"
)

// lockName is the subscriber_locks row a database test holds until it ends. The event store tests
// and the projection tests are separate binaries, and both count or drain the outbox, so they take
// this row in turn.
const lockName = "_dbtest"

// Hold blocks until this test is the only one holding lockName, and releases it when the test ends.
func Hold(t *testing.T, db *antdb.DB) {
	t.Helper()

	held := make(chan struct{})
	done := make(chan error, 1)
	stop := make(chan struct{})

	go func() {
		done <- db.InTx(context.Background(), func(ctx context.Context) error {
			_, err := db.Context(ctx).SubscriberLocks.Upsert(ctx,
				&models.SubscriberLock{Name: lockName},
				ant.OnConflict(&models.SubscriberLocks.Name).DoNothing())
			if err != nil {
				return err
			}

			_, err = db.Context(ctx).SubscriberLocks.
				Where(ant.Eq(&models.SubscriberLocks.Name, lockName)).
				ForUpdate().
				First(ctx)
			if err != nil {
				return err
			}

			close(held)
			<-stop

			return nil
		})
	}()

	select {
	case <-held:
		t.Cleanup(func() {
			close(stop)
			require.NoError(t, <-done)
		})
	case err := <-done:
		require.NoError(t, err)
	}
}
