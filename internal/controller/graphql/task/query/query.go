// Package query resolves the task queries.
package query

import (
	"context"
	"log/slog"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/gqlerr"
	"github.com/m7medvision/go-clean-template/internal/controller/graphql/model"
	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Query resolves the task queries.
type Query struct {
	qs *cqrs.Queries
	l  *slog.Logger
}

func New(b cqrs.Buses, l *slog.Logger) Query {
	return Query{qs: b.Queries, l: l}
}

func page[L cqrs.QueryOf[entity.List[mongotask.TaskWithAttributes]]](
	ctx context.Context, q Query, list L, op string,
) (*model.TaskList, error) {
	p, err := cqrs.SendQuery(ctx, q.qs, list)
	if err != nil {
		return nil, gqlerr.Map(ctx, q.l, err, op)
	}

	return &model.TaskList{Tasks: p.Items, Total: p.Total}, nil
}
