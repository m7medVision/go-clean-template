// Package query resolves the feature-flag fields of the GraphQL schema.
package query

import (
	"context"
	"log/slog"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/gqlerr"
	"github.com/m7medvision/go-clean-template/internal/controller/graphql/middleware"
	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	"github.com/m7medvision/go-clean-template/internal/usecase/flags/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Query resolves the flag queries.
type Query struct {
	qs *cqrs.Queries
	l  *slog.Logger
}

func New(b cqrs.Buses, l *slog.Logger) Query {
	return Query{qs: b.Queries, l: l}
}

func (q Query) Flags(ctx context.Context) (*flagentity.FlagValues, error) {
	caller, err := middleware.Caller(ctx)
	if err != nil {
		return nil, err
	}

	values, err := cqrs.SendQuery(ctx, q.qs, query.GetFlags{UserID: caller.UserID})
	if err != nil {
		return nil, gqlerr.Map(ctx, q.l, err, "flags")
	}

	return &values, nil
}
