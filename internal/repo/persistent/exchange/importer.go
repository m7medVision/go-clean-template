package exchange

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Importer turns every exchange_history row stored before conversions stored events into a
// conversion stream holding ConversionImported. A row with no conversion_id gets one first, so the
// row and its stream share it. eventstore.Backfill runs it once, inside its transaction, so the
// conversion ID it writes rolls back with the import.
type Importer struct {
	db *antdb.DB
}

var _ eventstore.Importer = (*Importer)(nil)

func NewImporter(db *antdb.DB) *Importer {
	return &Importer{db: db}
}

func (*Importer) Domain() string {
	return "exchange"
}

func (i *Importer) Import(ctx context.Context) ([]eventstore.Import, error) {
	return imports(ctx, i.db.Context(ctx))
}

// errRowNotUpdated is an update that matched no row: the conversion ID was not stored.
var errRowNotUpdated = errors.New("the row was not updated")

// assignment is a conversion ID still to store on a row that has none.
type assignment struct {
	RowID int64
	ID    uuid.UUID
}

func imports(ctx context.Context, db *models.AppDB) ([]eventstore.Import, error) {
	rows, err := db.ExchangeHistories.OrderBy(&models.ExchangeHistories.ID).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("ExchangeImporter - ExchangeHistories.All: %w", err)
	}

	planned, assign := planExchanges(rows)

	for _, a := range assign {
		n, err := db.ExchangeHistories.Where(
			ant.Eq(&models.ExchangeHistories.ID, a.RowID),
			ant.IsNull(&models.ExchangeHistories.ConversionID),
		).Update(ctx, ant.Set(&models.ExchangeHistories.ConversionID, &a.ID))
		if err != nil {
			return nil, fmt.Errorf("ExchangeImporter - ExchangeHistories.Update: %w", err)
		}

		if n != 1 {
			return nil, fmt.Errorf("ExchangeImporter - ExchangeHistories.Update row %d: %w", a.RowID, errRowNotUpdated)
		}
	}

	return planned, nil
}

// planExchanges returns the streams in the order the rows were stored, and the conversion IDs the
// rows that have none still need. A row that has one keeps it.
func planExchanges(rows []*models.ExchangeHistory) ([]eventstore.Import, []assignment) {
	imports := make([]eventstore.Import, len(rows))

	var assign []assignment

	for j, row := range rows {
		id, write := conversionID(row)
		if write {
			assign = append(assign, assignment{RowID: row.ID, ID: id})
		}

		c := exchangeentity.Conversion{
			From: row.FromCurrency, To: row.ToCurrency, Amount: row.Amount, Rate: row.Rate,
			Result: row.Result, RateDate: row.RateDate,
		}
		imports[j] = eventstore.Import{Aggregate: exchangeentity.ImportConversionAggregate(id.String(), row.UserID.String(), &c, row.CreatedAt)}
	}

	return imports, assign
}

// conversionID is the row's conversion ID, or a new one when the row has none. The bool reports
// that the new one still has to be stored.
func conversionID(row *models.ExchangeHistory) (uuid.UUID, bool) {
	if row.ConversionID != nil {
		return *row.ConversionID, false
	}

	return uuid.New(), true
}
