package antdb_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errWork = errors.New("work failed")

// database opens a database with the models' tables; a test that needs one skips itself without
// PG_URL.
func database(t *testing.T) *antdb.DB {
	t.Helper()

	url := os.Getenv("PG_URL")
	if url == "" {
		t.Skip("PG_URL is not set")
	}

	ctx := t.Context()

	db, err := antdb.Open(ctx, url, 5)
	require.NoError(t, err)

	t.Cleanup(db.Close)
	require.NoError(t, db.Context(ctx).EnsureCreated(ctx))

	return db
}

func save(ctx context.Context, t *testing.T, db *antdb.DB, domain string) {
	t.Helper()

	err := db.Context(ctx).BackfillMarkers.Insert(ctx, &models.BackfillMarker{Domain: domain})
	require.NoError(t, err)
}

func exists(ctx context.Context, t *testing.T, db *antdb.DB, domain string) bool {
	t.Helper()

	_, err := db.Context(ctx).BackfillMarkers.Find(ctx, domain)
	if errors.Is(err, ant.ErrNotFound) {
		return false
	}

	require.NoError(t, err)

	return true
}

func TestInTx_CommitsWhatTheWorkWrote(t *testing.T) {
	t.Parallel()

	db := database(t)
	ctx := t.Context()
	domain := uuid.NewString()

	err := db.InTx(ctx, func(ctx context.Context) error {
		save(ctx, t, db, domain)

		return nil
	})

	require.NoError(t, err)
	assert.True(t, exists(ctx, t, db, domain), "the committed row is there")
}

func TestInTx_RollsBackWhatTheWorkWroteWhenItFails(t *testing.T) {
	t.Parallel()

	db := database(t)
	ctx := t.Context()
	domain := uuid.NewString()

	err := db.InTx(ctx, func(ctx context.Context) error {
		save(ctx, t, db, domain)

		return errWork
	})

	require.ErrorIs(t, err, errWork)
	assert.False(t, exists(ctx, t, db, domain), "the rolled back row is gone")
}

func TestInTx_RollsBackAndPanicsWhenTheWorkPanics(t *testing.T) {
	t.Parallel()

	db := database(t)
	ctx := t.Context()
	domain := uuid.NewString()

	assert.Panics(t, func() {
		assert.NoError(t, db.InTx(ctx, func(ctx context.Context) error {
			save(ctx, t, db, domain)

			panic("work panicked")
		}))
	})

	assert.False(t, exists(ctx, t, db, domain), "the rolled back row is gone")
}

// An inner InTx joins the outer transaction instead of opening a second one, so the outermost call
// decides the outcome of everything written inside it.
func TestInTx_JoinsTheTransactionItIsCalledIn(t *testing.T) {
	t.Parallel()

	db := database(t)
	ctx := t.Context()
	outer, inner := uuid.NewString(), uuid.NewString()

	err := db.InTx(ctx, func(ctx context.Context) error {
		save(ctx, t, db, outer)

		if err := db.InTx(ctx, func(ctx context.Context) error {
			save(ctx, t, db, inner)

			return nil
		}); err != nil {
			return err
		}

		assert.True(t, exists(ctx, t, db, inner), "the inner row is there for the transaction")

		return errWork
	})

	require.ErrorIs(t, err, errWork)
	assert.False(t, exists(ctx, t, db, outer), "the outer row is gone")
	assert.False(t, exists(ctx, t, db, inner), "the inner row went with it")
}
