package user

import (
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
)

// ImportsFrom is what the importer returns for these rows and the identities linked to them.
func ImportsFrom(rows []*models.User, links []*models.UserIdentity) []eventstore.Import {
	return importsFrom(rows, links)
}

// PlanUser is the user row and identities one event writes.
func PlanUser(e entity.Event) (*models.User, []*models.UserIdentity, error) {
	return planUser(e)
}
