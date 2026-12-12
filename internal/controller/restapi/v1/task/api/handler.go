// Package api holds the task REST request and response types and the handler the command and query
// routes share.
package api

import (
	"context"
	"log/slog"

	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Tag is the OpenAPI tag of the task operations.
const Tag = "tasks"

// Handler is the task routes' buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

// ReadBack loads the task a command just wrote, as the response shows it.
func (h *Handler) ReadBack(ctx context.Context, userID, taskID string) (Task, error) {
	task, err := cqrs.SendQuery(ctx, h.Queries, query.GetTask{UserID: userID, TaskID: taskID})
	if err != nil {
		return Task{}, err
	}

	return newTask(&task), nil
}

// ListPage runs a task list query and returns its page.
func ListPage[Q cqrs.QueryOf[entity.List[mongotask.TaskWithAttributes]]](
	ctx context.Context, h *Handler, q Q, op string,
) (*ListTasksOutput, error) {
	page, err := cqrs.SendQuery(ctx, h.Queries, q)
	if err != nil {
		return nil, apierr.Problem(ctx, h.Log, err, op)
	}

	return &ListTasksOutput{Body: newTaskList(page)}, nil
}
