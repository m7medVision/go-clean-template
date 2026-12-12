package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func at() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }

func id() uuid.UUID { return uuid.MustParse("11111111-1111-4111-8111-111111111111") }

func TestUserRegisteredInsertsTheUser(t *testing.T) {
	t.Parallel()

	row, identities, err := user.PlanUser(userentity.UserRegistered{
		UserID: id().String(), Username: "jo", Email: "jo@example.com", PasswordHash: "h", At: at(),
	})
	require.NoError(t, err)

	assert.Equal(t, &models.User{
		ID: id(), Username: "jo", Email: "jo@example.com", PasswordHash: "h", CreatedAt: at(), UpdatedAt: at(),
	}, row)
	assert.Empty(t, identities)
}

func TestUserRegisteredViaOIDCInsertsTheUserAndTheIdentity(t *testing.T) {
	t.Parallel()

	row, identities, err := user.PlanUser(userentity.UserRegisteredViaOIDC{
		UserID: id().String(), Username: "jo", Email: "jo@example.com", Issuer: "iss", Subject: "sub", At: at(),
	})
	require.NoError(t, err)

	assert.Equal(t, &models.User{
		ID: id(), Username: "jo", Email: "jo@example.com", CreatedAt: at(), UpdatedAt: at(),
	}, row)
	assert.Equal(t, []*models.UserIdentity{{Issuer: "iss", Subject: "sub", UserID: id(), CreatedAt: at()}}, identities)
}

func TestUserImportedInsertsTheUserAndEachIdentity(t *testing.T) {
	t.Parallel()

	later := at().Add(time.Hour)

	row, identities, err := user.PlanUser(userentity.UserImported{
		UserID: id().String(), Username: "jo", Email: "jo@example.com", PasswordHash: "h", CreatedAt: at(), UpdatedAt: later,
		Identities: []userentity.UserIdentity{{Issuer: "a", Subject: "1", CreatedAt: at()}, {Issuer: "b", Subject: "2", CreatedAt: at()}},
	})
	require.NoError(t, err)

	assert.Equal(t, &models.User{
		ID: id(), Username: "jo", Email: "jo@example.com", PasswordHash: "h", CreatedAt: at(), UpdatedAt: later,
	}, row)
	assert.Len(t, identities, 2)
}

func TestTheUserProjectorHasACaseForEveryEventItHandles(t *testing.T) {
	t.Parallel()

	for _, e := range user.NewProjector(nil).Handles() {
		_, _, err := user.PlanUser(e)
		require.NotErrorIs(t, err, entity.ErrUnhandledEvent, e.EventType())
	}

	_, _, err := user.PlanUser(taskentity.TaskDeleted{})
	require.ErrorIs(t, err, entity.ErrUnhandledEvent)
}
