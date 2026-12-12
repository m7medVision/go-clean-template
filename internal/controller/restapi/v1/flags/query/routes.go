// Package query serves the v1 feature-flag operation over REST.
package query

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	flagquery "github.com/m7medvision/go-clean-template/internal/usecase/flags/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

const _tag = "flags"

type handler struct {
	qs *cqrs.Queries
	l  *slog.Logger
}

type getFlagsOutput struct {
	Body flagentity.FlagValues
}

func NewRoutes(api huma.API, b cqrs.Buses, l *slog.Logger) {
	h := &handler{qs: b.Queries, l: l}

	huma.Register(api, huma.Operation{
		OperationID: "get-flags",
		Summary:     "Show feature flags",
		Description: "Show every feature flag as the current user sees it, with the values the backend uses",
		Method:      http.MethodGet,
		Path:        "/v1/flags",
		Tags:        []string{_tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized),
	}, func(ctx context.Context, _ *struct{}) (*getFlagsOutput, error) {
		values, err := cqrs.SendQuery(ctx, h.qs, flagquery.GetFlags{UserID: authn.MustCaller(ctx).UserID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.l, err, "getFlags")
		}

		return &getFlagsOutput{Body: values}, nil
	})
}
