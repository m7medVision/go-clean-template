package query

import (
	"context"
	"fmt"

	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	exchangerepo "github.com/m7medvision/go-clean-template/internal/repo/exchange"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// GetConversion reads one of UserID's conversions: what a transport answers ConvertCurrency with.
// A missing one, or another user's, is exchangeentity.ErrConversionNotFound.
type GetConversion struct {
	cqrs.Query[exchangeentity.Conversion]

	UserID       string
	ConversionID string
}

type GetConversionHandler struct {
	Exchanges exchangerepo.ExchangeReadModel
}

func (h GetConversionHandler) Handle(ctx context.Context, q GetConversion) (exchangeentity.Conversion, error) {
	conversion, err := h.Exchanges.Conversion(ctx, q.ConversionID)
	if err != nil {
		return exchangeentity.Conversion{}, fmt.Errorf("GetConversion - h.Exchanges.Conversion: %w", err)
	}

	if err = conversion.ReadableBy(q.UserID); err != nil {
		return exchangeentity.Conversion{}, fmt.Errorf("GetConversion: %w", err)
	}

	return conversion, nil
}
