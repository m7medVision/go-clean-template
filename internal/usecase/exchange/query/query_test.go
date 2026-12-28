package query_test

import (
	"context"
	"testing"

	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/repomock"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestGetConversionReadsTheCallersConversionOnly(t *testing.T) {
	t.Parallel()

	want := exchangeentity.Conversion{UserID: "u1", From: "EUR", To: "USD"}
	history := repomock.NewMockExchangeReadModel(gomock.NewController(t))
	history.EXPECT().Conversion(gomock.Any(), "c1").Return(want, nil).Times(2)
	h := query.GetConversionHandler{Exchanges: history}

	got, err := h.Handle(context.Background(), query.GetConversion{UserID: "u1", ConversionID: "c1"})
	require.NoError(t, err)
	assert.Equal(t, want, got)

	_, err = h.Handle(context.Background(), query.GetConversion{UserID: "u2", ConversionID: "c1"})
	require.ErrorIs(t, err, exchangeentity.ErrConversionNotFound, "another user's conversion, as one that does not exist")
}

func TestGetExchangeHistoryTrimsTheSearch(t *testing.T) {
	t.Parallel()

	page := entity.List[exchangeentity.Conversion]{Total: 1, Items: []exchangeentity.Conversion{{From: "OMR", To: "CNY"}}}
	history := repomock.NewMockExchangeReadModel(gomock.NewController(t))
	history.EXPECT().History(gomock.Any(), "u1", "CNY", entity.Page{Limit: 10}).Return(page, nil)

	got, err := query.GetExchangeHistoryHandler{Exchanges: history}.
		Handle(context.Background(), query.GetExchangeHistory{UserID: "u1", Search: "  CNY  ", Limit: 10})

	require.NoError(t, err)
	assert.Equal(t, page, got)
}
