// Package command resolves the task mutations.
package command

import (
	"context"
	"log/slog"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/gqlerr"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Mutation resolves the task mutations.
type Mutation struct {
	cmds *cqrs.Commands
	qs   *cqrs.Queries
	l    *slog.Logger
}

func New(b cqrs.Buses, l *slog.Logger) Mutation {
	return Mutation{cmds: b.Commands, qs: b.Queries, l: l}
}

// result reads back the task a mutation wrote, as its answer.
func (m Mutation) result(ctx context.Context, userID, taskID, op string) (*mongotask.TaskWithAttributes, error) {
	task, err := cqrs.SendQuery(ctx, m.qs, query.GetTask{UserID: userID, TaskID: taskID})
	if err != nil {
		return nil, gqlerr.Map(ctx, m.l, err, op)
	}

	return &task, nil
}

// deref returns the description a mutation was given, or "" when it was left out.
func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
