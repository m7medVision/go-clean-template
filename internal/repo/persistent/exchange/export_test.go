package exchange

import (
	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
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

// ApplyExchange reports whether e is an event the projector applies.
func ApplyExchange(e entity.Event) error {
	switch e.(type) {
	case exchangeentity.CurrencyConverted, exchangeentity.ConversionImported:
		return nil
	default:
		return entity.ErrUnhandledEvent
	}
}
