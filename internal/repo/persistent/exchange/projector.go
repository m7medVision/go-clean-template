package exchange

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/shopspring/decimal"
	"github.com/skudra-go/ant"
)

// NewProjector keeps exchange_history, the exchange read model, up to date from the conversion
// events. The worker runs it.
func NewProjector(db *antdb.DB) projection.Projector {
	return projection.NewProjector("exchange", []string{"exchange_history"}, exchangeentity.ConversionEvents(), db, project)
}

// project applies one event to exchange_history. An existing conversion is left alone, so replaying
// one never duplicates it.
func project(ctx context.Context, db *models.AppDB, e *entity.RecordedEvent) error {
	switch ev := e.Event.(type) {
	case exchangeentity.CurrencyConverted:
		return insertConversion(ctx, db, ev.ConversionID, ev.UserID, ev.From, ev.To, ev.Amount, ev.Rate, ev.Result, ev.RateDate, ev.At)
	case exchangeentity.ConversionImported:
		return insertConversion(ctx, db, ev.ConversionID, ev.UserID, ev.From, ev.To, ev.Amount, ev.Rate, ev.Result, ev.RateDate, ev.CreatedAt)
	default:
		return entity.ErrUnhandledEvent
	}
}

func insertConversion(
	ctx context.Context, db *models.AppDB,
	conversionID, userID, from, to string, amount, rate, result decimal.Decimal, rateDate, created time.Time,
) error {
	id, err := uuid.Parse(conversionID)
	if err != nil {
		return fmt.Errorf("parse conversion id: %w", err)
	}

	owner, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("parse user id: %w", err)
	}

	_, err = db.ExchangeHistories.Upsert(ctx, &models.ExchangeHistory{
		ConversionID: &id, UserID: owner, FromCurrency: from, ToCurrency: to,
		Amount: amount, Rate: rate, Result: result, RateDate: rateDate, CreatedAt: created,
	}, ant.OnConflict(&models.ExchangeHistories.ConversionID).DoNothing())
	if err != nil {
		return fmt.Errorf("ExchangeHistories.Upsert: %w", err)
	}

	return nil
}
