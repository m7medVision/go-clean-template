// Package query registers the exchange REST queries.
package query

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/exchange/api"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

type exchangeHistoryInput struct {
	Search string `query:"search" required:"false" maxLength:"255" example:"CNY"`
	Limit  int    `query:"limit" default:"10" minimum:"1" maximum:"100"`
	Offset int    `query:"offset" default:"0" minimum:"0"`
}

type exchangeHistoryOutput struct {
	Body httpapi.ExchangeHistory
}

// Mount registers the exchange queries.
func Mount(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "exchange-history",
		Summary:     "Show conversion history",
		Description: "Show one page of the current user's currency conversions, newest first",
		Method:      http.MethodGet,
		Path:        "/v1/exchange/history",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized),
	}, func(ctx context.Context, input *exchangeHistoryInput) (*exchangeHistoryOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		history, err := cqrs.SendQuery(ctx, h.Queries,
			query.GetExchangeHistory{UserID: userID, Search: input.Search, Limit: input.Limit, Offset: input.Offset})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "exchangeHistory")
		}

		return &exchangeHistoryOutput{Body: httpapi.NewExchangeHistory(history)}, nil
	})
}
