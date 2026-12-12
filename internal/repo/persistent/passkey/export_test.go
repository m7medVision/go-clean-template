package passkey

import (
	"github.com/m7medvision/go-clean-template/internal/entity"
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
	case entity.PasskeyRegistered, entity.PasskeyImported, entity.PasskeyRenamed, entity.PasskeyUsed, entity.PasskeyDeleted:
		return nil
	default:
		return entity.ErrUnhandledEvent
	}
}
