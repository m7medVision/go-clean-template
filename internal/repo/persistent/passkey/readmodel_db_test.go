package passkey_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/passkey"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The read model and the guard are exercised against a real database; the tests skip themselves
// without PG_URL.
func database(t *testing.T) (context.Context, *antdb.DB) {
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

	return ctx, db
}

// assertPasskeys compares passkeys by value: a jsonb column reads back with the spacing Postgres
// stored, so the credentials are compared as JSON.
func assertPasskeys(t *testing.T, want, got []passkeyentity.Passkey) {
	t.Helper()

	require.Len(t, got, len(want))

	for i := range want {
		assert.Equal(t, want[i].ID, got[i].ID)
		assert.Equal(t, want[i].UserID, got[i].UserID)
		assert.Equal(t, want[i].Name, got[i].Name)
		assert.JSONEq(t, string(want[i].Credential), string(got[i].Credential))
		assert.Equal(t, want[i].CreatedAt, got[i].CreatedAt)
		assert.Equal(t, want[i].LastUsedAt, got[i].LastUsedAt)
	}
}

func store(t *testing.T, db *antdb.DB, userID uuid.UUID, at time.Time) passkeyentity.Passkey {
	t.Helper()

	ctx := t.Context()
	at = at.UTC().Truncate(time.Microsecond)

	credential := json.RawMessage(`{"id":"x"}`)
	row := models.WebauthnCredential{
		ID:         passkeyentity.PasskeyID(uuid.New().NodeID()),
		UserID:     userID,
		Name:       "passkey-" + uuid.NewString(),
		Credential: credential,
		CreatedAt:  at,
	}

	require.NoError(t, db.Context(ctx).WebauthnCredentials.Insert(ctx, &row))

	return passkeyentity.Passkey{
		ID:         row.ID,
		UserID:     userID.String(),
		Name:       row.Name,
		Credential: credential,
		CreatedAt:  at,
	}
}

func TestGetReadsThePasskey(t *testing.T) {
	t.Parallel()

	ctx, db := database(t)
	want := store(t, db, uuid.New(), time.Now().UTC())

	got, err := passkey.NewReadModel(db).Get(ctx, want.ID)

	require.NoError(t, err)
	assertPasskeys(t, []passkeyentity.Passkey{want}, []passkeyentity.Passkey{got})
}

func TestGetOfAPasskeyThatIsNotThereIsNotFound(t *testing.T) {
	t.Parallel()

	ctx, db := database(t)

	_, err := passkey.NewReadModel(db).Get(ctx, passkeyentity.PasskeyID(uuid.New().NodeID()))

	require.ErrorIs(t, err, passkeyentity.ErrPasskeyNotFound)
}

func TestListByUserReadsTheUsersPasskeysOldestFirst(t *testing.T) {
	t.Parallel()

	ctx, db := database(t)
	userID := uuid.New()
	at := time.Now().UTC()

	older := store(t, db, userID, at.Add(-time.Hour))
	newer := store(t, db, userID, at)
	store(t, db, uuid.New(), at)

	got, err := passkey.NewReadModel(db).ListByUser(ctx, userID.String())

	require.NoError(t, err)
	assertPasskeys(t, []passkeyentity.Passkey{older, newer}, got)
}

func TestBurnRecordsAChallengeOnce(t *testing.T) {
	t.Parallel()

	ctx, db := database(t)
	guard := passkey.NewGuard(db)
	hash := uuid.New().NodeID()
	expiresAt := time.Now().UTC().Add(time.Hour)

	err := guard.Burn(ctx, hash, expiresAt, func(context.Context) error { return nil })
	require.NoError(t, err)

	err = guard.Burn(ctx, hash, expiresAt, func(context.Context) error { return nil })
	require.ErrorIs(t, err, passkeyentity.ErrPasskeyChallengeUsed)
}

func TestBurnForgetsTheExpiredChallenges(t *testing.T) {
	t.Parallel()

	ctx, db := database(t)
	guard := passkey.NewGuard(db)
	expired := uuid.New().NodeID()

	require.NoError(t, db.Context(ctx).WebauthnUsedChallenges.Insert(ctx, &models.WebauthnUsedChallenge{
		ChallengeHash: expired,
		ExpiresAt:     time.Now().UTC().Add(-time.Hour),
	}))

	err := guard.Burn(ctx, uuid.New().NodeID(), time.Now().UTC().Add(time.Hour), func(context.Context) error { return nil })
	require.NoError(t, err)

	found, err := db.Context(ctx).WebauthnUsedChallenges.
		Where(ant.Col(&models.WebauthnUsedChallenges.ChallengeHash).Eq(expired)).
		Exists(ctx)

	require.NoError(t, err)
	assert.False(t, found, "the expired challenge is gone")
}

func TestBurnRollsBackWhatThenWroteWhenItFails(t *testing.T) {
	t.Parallel()

	ctx, db := database(t)
	guard := passkey.NewGuard(db)
	userID := uuid.New()

	err := guard.Burn(ctx, uuid.New().NodeID(), time.Now().UTC().Add(time.Hour), func(ctx context.Context) error {
		require.NoError(t, db.Context(ctx).Users.Insert(ctx, &models.User{
			ID: userID, Username: "u", Email: "u@example.com", PasswordHash: "h",
			CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}))

		return assert.AnError
	})

	require.ErrorIs(t, err, assert.AnError)

	found, err := db.Context(ctx).Users.Where(ant.Eq(&models.Users.ID, userID)).Exists(ctx)
	require.NoError(t, err)
	assert.False(t, found, "the user written inside the failed transaction is gone")
}
