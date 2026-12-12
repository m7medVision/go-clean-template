package exchange_test

import (
	"context"
	"net/http"

	"github.com/m7medvision/go-clean-template/internal/controller/restapi/resttest"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/exchange"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// fakeExchange answers the exchange command and queries on real buses: ConvertCurrency writes
// converted, which GetConversion reads back.
type fakeExchange struct {
	converted exchangeentity.Conversion

	// gotLimit and gotOffset record what GetExchangeHistory was asked.
	gotLimit, gotOffset int
}

func (f *fakeExchange) buses() cqrs.Buses {
	b := resttest.NewBuses()

	cqrs.HandleCommand(b.Commands, cqrs.HandlerFunc[command.ConvertCurrency, entity.Written](
		func(context.Context, command.ConvertCurrency) (entity.Written, error) {
			return entity.Written{ID: "c1"}, nil
		}))
	cqrs.HandleQuery(b.Queries, cqrs.HandlerFunc[query.GetConversion, exchangeentity.Conversion](
		func(context.Context, query.GetConversion) (exchangeentity.Conversion, error) { return f.converted, nil }))
	cqrs.HandleQuery(b.Queries, cqrs.HandlerFunc[query.GetExchangeHistory, entity.List[exchangeentity.Conversion]](
		func(_ context.Context, q query.GetExchangeHistory) (entity.List[exchangeentity.Conversion], error) {
			f.gotLimit, f.gotOffset = q.Limit, q.Offset

			return entity.List[exchangeentity.Conversion]{Items: []exchangeentity.Conversion{f.converted}, Total: 11}, nil
		}))

	return b
}

// newRouter serves the REST router over e's buses.
func newRouter(e *fakeExchange) http.Handler {
	return resttest.NewRouter(e.buses(), exchange.NewRoutes)
}
