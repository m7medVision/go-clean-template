package exchange_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func legacy(id int64, conversionID *uuid.UUID, userID uuid.UUID) *models.ExchangeHistory {
	return &models.ExchangeHistory{
		ID: id, ConversionID: conversionID, UserID: userID, FromCurrency: "OMR", ToCurrency: "CNY",
		Amount: decimal.RequireFromString("100"), Rate: decimal.RequireFromString("17.4"),
		Result: decimal.RequireFromString("1740.00"), RateDate: rateDate(), CreatedAt: at(),
	}
}

func imported(t *testing.T, a entity.Aggregate) exchangeentity.ConversionImported {
	t.Helper()

	require.Len(t, a.Pending(), 1)

	e, ok := a.Pending()[0].(exchangeentity.ConversionImported)
	require.True(t, ok)

	return e
}

func TestEachExchangeRowBecomesAStreamHoldingConversionImported(t *testing.T) {
	t.Parallel()

	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	c1 := uuid.MustParse("cccccccc-cccc-4ccc-8ccc-cccccccccccc")

	imports, given := exchange.PlanExchanges([]*models.ExchangeHistory{legacy(1, &c1, userID)})
	require.Len(t, imports, 1)

	assert.Equal(t, exchangeentity.ConversionStreamID(c1.String()), imports[0].Aggregate.StreamID())

	e := imported(t, imports[0].Aggregate)
	assert.Equal(t, c1.String(), e.ConversionID)
	assert.Equal(t, userID.String(), e.UserID)
	assert.Equal(t, at(), e.CreatedAt)
	assert.True(t, decimal.RequireFromString("1740.00").Equal(e.Result))
	assert.Empty(t, given, "a row that has its conversion ID keeps it")
}

func TestARowWithoutAConversionIDGetsOneItsStreamShares(t *testing.T) {
	t.Parallel()

	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")

	imports, given := exchange.PlanExchanges([]*models.ExchangeHistory{legacy(7, nil, userID)})
	require.Len(t, given, 1)

	assert.Equal(t, int64(7), given[0].RowID)
	assert.Equal(t, given[0].ID.String(), imported(t, imports[0].Aggregate).ConversionID)
}
