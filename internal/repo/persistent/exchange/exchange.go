// Package exchange implements the exchange read model on Postgres (exchange_history), the projector
// that writes it from the conversion events, and the importer that turns rows stored before
// conversions stored events into events.
package exchange

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	exchangerepo "github.com/m7medvision/go-clean-template/internal/repo/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Repo reads exchange_history. Its queries join the transaction the context carries.
type Repo struct {
	db *antdb.DB
}

func NewReadModel(db *antdb.DB) exchangerepo.ExchangeReadModel {
	return &Repo{db: db}
}

// Conversion reads the conversion with conversionID. An ID other than a UUID as the app writes
// them, in lower case, names no conversion, so it is exchangeentity.ErrConversionNotFound, not the error
// exchange_history.conversion_id would raise.
func (r *Repo) Conversion(ctx context.Context, conversionID string) (exchangeentity.Conversion, error) {
	id, err := uuid.Parse(conversionID)
	if err != nil || id.String() != conversionID {
		return exchangeentity.Conversion{}, exchangeentity.ErrConversionNotFound
	}

	row, err := r.db.Context(ctx).ExchangeHistories.
		Where(ant.Eq(&models.ExchangeHistories.ConversionID, &id)).
		First(ctx)
	if err != nil {
		if errors.Is(err, ant.ErrNotFound) {
			return exchangeentity.Conversion{}, exchangeentity.ErrConversionNotFound
		}

		return exchangeentity.Conversion{}, fmt.Errorf("ExchangeReadModel - Conversion - ExchangeHistories.First: %w", err)
	}

	return exchangeentity.Conversion{
		UserID: row.UserID.String(), From: row.FromCurrency, To: row.ToCurrency, Amount: row.Amount,
		Rate: row.Rate, Result: row.Result, RateDate: row.RateDate,
	}, nil
}

// History returns one page of the user's conversions, newest first, and their total count.
func (r *Repo) History(
	ctx context.Context, userID, search string, page entity.Page,
) (entity.List[exchangeentity.Conversion], error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return entity.List[exchangeentity.Conversion]{}, fmt.Errorf("ExchangeReadModel - History - uuid.Parse: %w", err)
	}

	q := r.db.Context(ctx).ExchangeHistories.Where(ant.Eq(&models.ExchangeHistories.UserID, id))

	if search != "" {
		pattern := containsPattern(search)
		q = q.Where(ant.Or(
			ant.ILike(&models.ExchangeHistories.FromCurrency, pattern),
			ant.ILike(&models.ExchangeHistories.ToCurrency, pattern),
		))
	}

	total, err := q.Count(ctx)
	if err != nil {
		return entity.List[exchangeentity.Conversion]{}, fmt.Errorf("ExchangeReadModel - History - Count: %w", err)
	}

	rows, err := q.
		OrderByDesc(&models.ExchangeHistories.CreatedAt).
		ThenByDesc(&models.ExchangeHistories.ID).
		Limit(page.Size()).
		Offset(page.Offset).
		All(ctx)
	if err != nil {
		return entity.List[exchangeentity.Conversion]{}, fmt.Errorf("ExchangeReadModel - History - All: %w", err)
	}

	history := make([]exchangeentity.Conversion, 0, len(rows))
	for _, row := range rows {
		history = append(history, exchangeentity.Conversion{
			UserID:   userID,
			From:     row.FromCurrency,
			To:       row.ToCurrency,
			Amount:   row.Amount,
			Rate:     row.Rate,
			Result:   row.Result,
			RateDate: row.RateDate,
		})
	}

	return entity.List[exchangeentity.Conversion]{Items: history, Total: int(total)}, nil
}

func containsPattern(search string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)

	return "%" + escaped + "%"
}
