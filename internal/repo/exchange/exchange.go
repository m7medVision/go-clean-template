package exchange

import (
	"context"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/shopspring/decimal"
)

//go:generate mockgen -source=exchange.go -destination=../repomock/exchange.go -package=repomock

type (
	// ExchangeReadModel reads exchange_history, which only the exchange projector writes. History is
	// one page of the user's conversions, newest first, matching Search when it is set, and their
	// total count. Conversion of a
	// missing conversion, or of an ID that is not a UUID, is exchangeentity.ErrConversionNotFound; whether
	// the caller may read it is exchangeentity.Conversion's rule.
	ExchangeReadModel interface {
		History(ctx context.Context, userID, search string, page entity.Page) (entity.List[exchangeentity.Conversion], error)
		Conversion(ctx context.Context, conversionID string) (exchangeentity.Conversion, error)
	}

	// ExchangeWebAPI fetches the reference rate from one currency to another, and the date it
	// was published. A currency the provider does not know is exchangeentity.ErrUnsupportedCurrency. Any
	// other failure of the provider (unreachable, timed out, an error status or result, a body that
	// does not decode) is exchangeentity.ErrRatesUnavailable; a canceled ctx is neither.
	ExchangeWebAPI interface {
		Rate(ctx context.Context, from, to string) (decimal.Decimal, time.Time, error)
	}
)
