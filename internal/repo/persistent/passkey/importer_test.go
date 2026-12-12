package passkey_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/passkey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEachPasskeyRowBecomesAStreamHoldingPasskeyImported(t *testing.T) {
	t.Parallel()

	used := at().Add(time.Hour)
	owner := uuid.MustParse("11111111-1111-4111-8111-111111111111")

	imports := passkey.ImportsFrom([]*models.WebauthnCredential{
		{ID: id(), UserID: owner, Name: "Laptop", Credential: credential(), CreatedAt: at(), LastUsedAt: &used},
		{ID: passkeyentity.PasskeyID{5}, UserID: owner, Name: "Phone", Credential: credential(), CreatedAt: at()},
	})
	require.Len(t, imports, 2)

	assert.Equal(t, passkeyentity.PasskeyStreamID(id()), imports[0].Aggregate.StreamID())
	assert.Equal(t, []entity.Event{passkeyentity.PasskeyImported{
		PasskeyID: id(), UserID: owner.String(), Name: "Laptop", Credential: credential(), CreatedAt: at(), LastUsedAt: &used,
	}}, imports[0].Aggregate.Pending())
	assert.Equal(t, passkeyentity.PasskeyStreamID(passkeyentity.PasskeyID{5}), imports[1].Aggregate.StreamID())
}
