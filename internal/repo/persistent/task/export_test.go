package task

import (
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
)

// ImportsFrom is what the importer returns for these rows.
func ImportsFrom(rows []*models.Task) []eventstore.Import {
	return importsFrom(rows)
}

// ApplyTask reports whether e is an event the projector applies. A parse failure is not "unhandled".
func ApplyTask(e entity.Event) error {
	switch e.(type) {
	case entity.TaskCreated, entity.TaskImported, entity.TaskUpdated, entity.TaskTransitioned, entity.TaskDeleted:
		return nil
	default:
		return entity.ErrUnhandledEvent
	}
}
