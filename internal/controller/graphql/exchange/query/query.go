// Package query resolves the exchange history field.
package query

import (
	"context"
	"log/slog"
	"time"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/gqlerr"
	"github.com/m7medvision/go-clean-template/internal/controller/graphql/middleware"
	"github.com/m7medvision/go-clean-template/internal/controller/graphql/model"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Query resolves the exchange queries.
type Query struct {
	qs *cqrs.Queries
	l  *slog.Logger
}

func New(b cqrs.Buses, l *slog.Logger) Query {
	return Query{qs: b.Queries, l: l}
}

func (q Query) ExchangeHistory(ctx context.Context, search *string, limit, offset int) (*model.ConversionList, error) {
	caller, err := middleware.Caller(ctx)
	if err != nil {
		return nil, err
	}

	term := ""
	if search != nil {
		term = *search
	}

	history, err := cqrs.SendQuery(ctx, q.qs,
		query.GetExchangeHistory{UserID: caller.UserID, Search: term, Limit: limit, Offset: offset})
	if err != nil {
		return nil, gqlerr.Map(ctx, q.l, err, "exchangeHistory")
	}

	return newConversionList(history), nil
}

// newConversionList carries the history's decimals as strings, so no precision is lost to a
// floating-point JSON number.
func newConversionList(history entity.List[exchangeentity.Conversion]) *model.ConversionList {
	conversions := make([]model.Conversion, len(history.Items))
	for i, c := range history.Items {
		conversions[i] = model.Conversion{
			From:     c.From,
			To:       c.To,
			Amount:   c.Amount.String(),
			Rate:     c.Rate.String(),
			Result:   c.ResultString(),
			RateDate: c.RateDate.Format(time.DateOnly),
		}
	}

	return &model.ConversionList{Conversions: conversions, Total: history.Total}
}
