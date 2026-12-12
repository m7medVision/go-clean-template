package user_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func userRow(id uuid.UUID, name string) *models.User {
	return &models.User{
		ID: id, Username: name, Email: name + "@example.com", PasswordHash: "h", CreatedAt: at(), UpdatedAt: at(),
	}
}

func TestEachUserRowBecomesAStreamHoldingUserImportedWithItsClaims(t *testing.T) {
	t.Parallel()

	jo := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	al := uuid.MustParse("22222222-2222-4222-8222-222222222222")

	imports := user.ImportsFrom(
		[]*models.User{userRow(jo, "jo"), userRow(al, "al")},
		[]*models.UserIdentity{{Issuer: "iss", Subject: "sub", UserID: al, CreatedAt: at()}},
	)
	require.Len(t, imports, 2)

	assert.Equal(t, userentity.UserStreamID(jo.String()), imports[0].Aggregate.StreamID())
	assert.Equal(t, []entity.Event{userentity.UserImported{
		UserID: jo.String(), Username: "jo", Email: "jo@example.com", PasswordHash: "h", CreatedAt: at(), UpdatedAt: at(),
	}}, imports[0].Aggregate.Pending())

	claimed := map[string]string{}
	for _, c := range imports[1].Claims {
		claimed[c.Scope] = c.Value
		assert.Equal(t, al.String(), c.Owner)
	}

	assert.Equal(t, map[string]string{
		userentity.ClaimUserEmail:    "al@example.com",
		userentity.ClaimUserUsername: "al",
		userentity.ClaimOIDCIdentity: userentity.OIDCIdentity("iss", "sub"),
	}, claimed)
}
