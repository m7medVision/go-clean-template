// Package api holds the task gRPC response constructors and the handler the command and query
// methods share.
package api

import (
	"context"
	"log/slog"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/response"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler is the task service's buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

// ReadBack loads the task a command just wrote, as the response shows it.
func (h *Handler) ReadBack(ctx context.Context, userID, taskID string) (*v1.TaskResponse, error) {
	task, err := cqrs.SendQuery(ctx, h.Queries, query.GetTask{UserID: userID, TaskID: taskID})
	if err != nil {
		return nil, err
	}

	return NewTaskResponse(&task), nil
}

// ListPage runs a task list query and returns its page.
func ListPage[Q cqrs.QueryOf[entity.List[mongotask.TaskWithAttributes]]](
	ctx context.Context, h *Handler, q Q, op string,
) (*v1.ListTasksResponse, error) {
	page, err := cqrs.SendQuery(ctx, h.Queries, q)
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, op)
	}

	return NewListTasksResponse(page.Items, page.Total), nil
}

func NewTaskResponse(task *mongotask.TaskWithAttributes) *v1.TaskResponse {
	return &v1.TaskResponse{
		Attributes:  newAttributes(task.Attributes),
		Id:          task.ID,
		UserId:      task.UserID,
		Title:       task.Title,
		Description: task.Description,
		Status:      string(task.Status),
		CreatedAt:   response.Time(task.CreatedAt),
		UpdatedAt:   response.Time(task.UpdatedAt),
	}
}

func newAttributes(a mongotask.Attributes) *v1.TaskAttributes {
	out := &v1.TaskAttributes{Estimate: a.Estimate, Labels: a.Labels}
	if a.Priority != nil {
		p := string(*a.Priority)
		out.Priority = &p
	}

	return out
}

func NewListTasksResponse(tasks []mongotask.TaskWithAttributes, total int) *v1.ListTasksResponse {
	pbTasks := make([]*v1.TaskResponse, len(tasks))
	for i := range tasks {
		pbTasks[i] = NewTaskResponse(&tasks[i])
	}

	return &v1.ListTasksResponse{
		Tasks: pbTasks,
		Total: response.Count(total),
	}
}
