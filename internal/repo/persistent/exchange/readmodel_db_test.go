package exchange_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The read model is exercised against a real database; the test skips itself without PG_URL.
func readModel(t *testing.T) (context.Context, *antdb.DB, uuid.UUID) {
	t.Helper()

	url := os.Getenv("PG_URL")
	if url == "" {
		t.Skip("PG_URL is not set")
	}

	ctx := t.Context()

	db, err := antdb.Open(ctx, url, 5)
	require.NoError(t, err)

	t.Cleanup(db.Close)
	require.NoError(t, db.Context(ctx).EnsureCreated(ctx))

	return ctx, db, uuid.New()
}

func store(t *testing.T, db *antdb.DB, userID, conversionID uuid.UUID, at time.Time) exchangeentity.Conversion {
	t.Helper()

	ctx := t.Context()
	at = at.UTC().Truncate(time.Microsecond)

	row := models.ExchangeHistory{
		ConversionID: &conversionID,
		UserID:       userID,
		FromCurrency: "EUR",
		ToCurrency:   "USD",
		Amount:       decimal.RequireFromString("10.50"),
		Rate:         decimal.RequireFromString("1.10"),
		Result:       decimal.RequireFromString("11.55"),
		RateDate:     at.Truncate(24 * time.Hour),
		CreatedAt:    at,
	}

	require.NoError(t, db.Context(ctx).ExchangeHistories.Insert(ctx, &row))

	return exchangeentity.Conversion{
		UserID: userID.String(), From: row.FromCurrency, To: row.ToCurrency, Amount: row.Amount,
		Rate: row.Rate, Result: row.Result, RateDate: row.RateDate,
	}
}

// assertConversions compares conversions by value: a numeric column reads back with the scale
// Postgres stored, so the decimals are equal without being identical.
func assertConversions(t *testing.T, want, got []exchangeentity.Conversion) {
	t.Helper()

	require.Len(t, got, len(want))

	for i := range want {
		assert.Equal(t, want[i].UserID, got[i].UserID)
		assert.Equal(t, want[i].From, got[i].From)
		assert.Equal(t, want[i].To, got[i].To)
		assert.True(t, want[i].Amount.Equal(got[i].Amount), "amount %s", got[i].Amount)
		assert.True(t, want[i].Rate.Equal(got[i].Rate), "rate %s", got[i].Rate)
		assert.True(t, want[i].Result.Equal(got[i].Result), "result %s", got[i].Result)
		assert.Equal(t, want[i].RateDate, got[i].RateDate)
	}
}

func TestConversionReadsTheConversion(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	conversionID := uuid.New()
	want := store(t, db, userID, conversionID, time.Now().UTC())

	got, err := exchange.NewReadModel(db).Conversion(ctx, conversionID.String())

	require.NoError(t, err)
	assertConversions(t, []exchangeentity.Conversion{want}, []exchangeentity.Conversion{got})
}

func TestConversionOfAConversionThatIsNotThereIsNotFound(t *testing.T) {
	t.Parallel()

	ctx, db, _ := readModel(t)

	_, err := exchange.NewReadModel(db).Conversion(ctx, uuid.NewString())

	require.ErrorIs(t, err, exchangeentity.ErrConversionNotFound)
}

func TestHistoryReadsTheUsersConversionsNewestFirst(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	older := store(t, db, userID, uuid.New(), at.Add(-time.Hour))
	newer := store(t, db, userID, uuid.New(), at)
	store(t, db, uuid.New(), uuid.New(), at)

	got, err := exchange.NewReadModel(db).History(ctx, userID.String(), "", entity.Page{})

	require.NoError(t, err)
	assert.Equal(t, 2, got.Total)
	assertConversions(t, []exchangeentity.Conversion{newer, older}, got.Items)
}

func TestHistoryReadsOnePage(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	store(t, db, userID, uuid.New(), at.Add(-2*time.Hour))
	middle := store(t, db, userID, uuid.New(), at.Add(-time.Hour))
	store(t, db, userID, uuid.New(), at)

	got, err := exchange.NewReadModel(db).History(ctx, userID.String(), "", entity.Page{Limit: 1, Offset: 1})

	require.NoError(t, err)
	assert.Equal(t, 3, got.Total)
	assertConversions(t, []exchangeentity.Conversion{middle}, got.Items)
}

func storePair(
	t *testing.T, db *antdb.DB, userID uuid.UUID, from, to string, at time.Time,
) exchangeentity.Conversion {
	t.Helper()

	ctx := t.Context()
	at = at.UTC().Truncate(time.Microsecond)
	conversionID := uuid.New()

	row := models.ExchangeHistory{
		ConversionID: &conversionID,
		UserID:       userID,
		FromCurrency: from,
		ToCurrency:   to,
		Amount:       decimal.RequireFromString("10.50"),
		Rate:         decimal.RequireFromString("1.10"),
		Result:       decimal.RequireFromString("11.55"),
		RateDate:     at.Truncate(24 * time.Hour),
		CreatedAt:    at,
	}

	require.NoError(t, db.Context(ctx).ExchangeHistories.Insert(ctx, &row))

	return exchangeentity.Conversion{
		UserID: userID.String(), From: row.FromCurrency, To: row.ToCurrency, Amount: row.Amount,
		Rate: row.Rate, Result: row.Result, RateDate: row.RateDate,
	}
}

func TestHistoryFindsAConversionByCurrencyAcrossPages(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	storePair(t, db, userID, "USD", "EUR", at)
	wanted := storePair(t, db, userID, "OMR", "CNY", at.Add(-time.Hour))
	storePair(t, db, uuid.New(), "OMR", "CNY", at)

	got, err := exchange.NewReadModel(db).History(ctx, userID.String(), "cny", entity.Page{Limit: 1})

	require.NoError(t, err)
	assert.Equal(t, 1, got.Total)
	assertConversions(t, []exchangeentity.Conversion{wanted}, got.Items)
}

func TestHistorySearchTreatsWildcardsAsLiterals(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	storePair(t, db, userID, "EUR", "USD", at)
	storePair(t, db, userID, "GBP", "JPY", at.Add(-time.Minute))

	got, err := exchange.NewReadModel(db).History(ctx, userID.String(), "%", entity.Page{})

	require.NoError(t, err)
	assert.Equal(t, 0, got.Total)
	assert.Empty(t, got.Items)
}
