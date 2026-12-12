package user

import (
	"context"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/queries"
)

// ImportsFrom is what the importer returns for these rows and the identities linked to them.
func ImportsFrom(rows []*models.User, links []*models.UserIdentity) []eventstore.Import {
	return importsFrom(rows, links)
}

// Project is what the projector writes through q for e.
func Project(ctx context.Context, q queries.Querier, e *entity.RecordedEvent) error {
	return project(ctx, q, e)
}
