// Package query is the task gRPC queries.
package query

import (
	"context"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/task/api"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
)

// Handler serves the task queries. The server embeds it.
type Handler struct {
	*api.Handler
}

func (h *Handler) GetTask(ctx context.Context, req *v1.GetTaskRequest) (*v1.TaskResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	resp, err := h.ReadBack(ctx, userID, req.GetId())
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "GetTask")
	}

	return resp, nil
}

func (h *Handler) ListTasks(ctx context.Context, req *v1.ListTasksRequest) (*v1.ListTasksResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	return api.ListPage(ctx, h.Handler, query.ListTasks{
		UserID: userID, Status: taskentity.TaskStatusFilter(taskentity.TaskStatus(req.GetStatus())),
		Search: req.GetSearch(), Limit: int(req.GetLimit()), Offset: int(req.GetOffset()),
	}, "ListTasks")
}

func (h *Handler) ListAllTasks(ctx context.Context, req *v1.ListTasksRequest) (*v1.ListTasksResponse, error) {
	search := req.GetSearch()

	return api.ListPage(ctx, h.Handler, query.ListAllTasks{
		Principal: authn.MustCaller(ctx).Principal, Status: taskentity.TaskStatusFilter(taskentity.TaskStatus(req.GetStatus())),
		Search: &search, Limit: int(req.GetLimit()), Offset: int(req.GetOffset()),
	}, "ListAllTasks")
}
