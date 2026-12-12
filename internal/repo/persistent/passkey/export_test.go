package passkey

import (
	"github.com/m7medvision/go-clean-template/internal/entity"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
)

// ImportsFrom is what the importer returns for these rows.
func ImportsFrom(rows []*models.WebauthnCredential) []eventstore.Import {
	return importsFrom(rows)
}

// ApplyPasskey reports whether e is an event the projector applies.
func ApplyPasskey(e entity.Event) error {
	switch e.(type) {
	case passkeyentity.PasskeyRegistered, passkeyentity.PasskeyImported, passkeyentity.PasskeyRenamed, passkeyentity.PasskeyUsed, passkeyentity.PasskeyDeleted:
		return nil
	default:
		return entity.ErrUnhandledEvent
	}
}
