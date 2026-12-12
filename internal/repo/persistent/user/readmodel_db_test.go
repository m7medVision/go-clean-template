package user_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/user"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The read model is exercised against a real database; the test skips itself without PG_URL.
func readModel(t *testing.T) (context.Context, *antdb.DB, userentity.User) {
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

	at := time.Now().UTC().Truncate(time.Microsecond)
	stored := models.User{
		ID:           uuid.New(),
		Username:     "user-" + uuid.NewString(),
		Email:        uuid.NewString() + "@example.com",
		PasswordHash: "hash",
		CreatedAt:    at,
		UpdatedAt:    at,
	}

	require.NoError(t, db.Context(ctx).Users.Insert(ctx, &stored))

	return ctx, db, userentity.User{
		ID:           stored.ID.String(),
		Username:     stored.Username,
		Email:        stored.Email,
		PasswordHash: stored.PasswordHash,
		CreatedAt:    at,
		UpdatedAt:    at,
	}
}

func TestByIDReadsTheUser(t *testing.T) {
	t.Parallel()

	ctx, db, want := readModel(t)

	got, err := user.NewReadModel(db).ByID(ctx, want.ID)

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestByIDOfAUserThatIsNotThereIsNotFound(t *testing.T) {
	t.Parallel()

	ctx, db, _ := readModel(t)

	_, err := user.NewReadModel(db).ByID(ctx, uuid.NewString())

	require.ErrorIs(t, err, userentity.ErrUserNotFound)
}

func TestByEmailReadsTheUser(t *testing.T) {
	t.Parallel()

	ctx, db, want := readModel(t)

	got, err := user.NewReadModel(db).ByEmail(ctx, want.Email)

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestByEmailOfAUserThatIsNotThereIsNotFound(t *testing.T) {
	t.Parallel()

	ctx, db, _ := readModel(t)

	_, err := user.NewReadModel(db).ByEmail(ctx, uuid.NewString()+"@example.com")

	require.ErrorIs(t, err, userentity.ErrUserNotFound)
}
