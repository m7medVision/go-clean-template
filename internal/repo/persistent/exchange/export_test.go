package exchange

import (
	"context"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/queries"
)

// ConversionAssignment is a row that still needs its stream's conversion ID stored.
type ConversionAssignment struct {
	RowID int64
	ID    uuid.UUID
}

// PlanExchanges is the streams the importer builds from these rows, and the rows that still need
// the conversion ID of their stream stored.
func PlanExchanges(rows []*models.ExchangeHistory) ([]eventstore.Import, []ConversionAssignment) {
	planned, assign := planExchanges(rows)
	out := make([]ConversionAssignment, len(assign))

	for i, a := range assign {
		out[i] = ConversionAssignment(a)
	}

	return planned, out
}

// Project is what the projector writes through q for e.
func Project(ctx context.Context, q queries.Querier, e *entity.RecordedEvent) error {
	return project(ctx, q, e)
}
