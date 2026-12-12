// Package task serves TaskService (docs/proto/v1/task.proto) over gRPC.
package task

import (
	"context"
	"log/slog"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/task/api"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/task/command"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/task/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Server is TaskService. The command and query handlers are embedded under names, and each method
// below forwards to one of them: UnimplementedTaskServiceServer already has every method, so an
// unnamed embed of both handlers would leave those selectors ambiguous.
type Server struct {
	v1.UnimplementedTaskServiceServer

	commands command.Handler
	queries  query.Handler
}

func New(b cqrs.Buses, l *slog.Logger) v1.TaskServiceServer {
	h := &api.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	return &Server{
		commands: command.Handler{Handler: h},
		queries:  query.Handler{Handler: h},
	}
}

func (s *Server) CreateTask(ctx context.Context, req *v1.CreateTaskRequest) (*v1.TaskResponse, error) {
	return s.commands.CreateTask(ctx, req)
}

func (s *Server) UpdateTask(ctx context.Context, req *v1.UpdateTaskRequest) (*v1.TaskResponse, error) {
	return s.commands.UpdateTask(ctx, req)
}

func (s *Server) TransitionTask(ctx context.Context, req *v1.TransitionTaskRequest) (*v1.TaskResponse, error) {
	return s.commands.TransitionTask(ctx, req)
}

func (s *Server) DeleteTask(ctx context.Context, req *v1.DeleteTaskRequest) (*v1.DeleteTaskResponse, error) {
	return s.commands.DeleteTask(ctx, req)
}

func (s *Server) UpdateTaskAttributes(ctx context.Context, req *v1.UpdateTaskAttributesRequest) (*v1.TaskResponse, error) {
	return s.commands.UpdateTaskAttributes(ctx, req)
}

func (s *Server) GetTask(ctx context.Context, req *v1.GetTaskRequest) (*v1.TaskResponse, error) {
	return s.queries.GetTask(ctx, req)
}

func (s *Server) ListTasks(ctx context.Context, req *v1.ListTasksRequest) (*v1.ListTasksResponse, error) {
	return s.queries.ListTasks(ctx, req)
}

func (s *Server) ListAllTasks(ctx context.Context, req *v1.ListTasksRequest) (*v1.ListTasksResponse, error) {
	return s.queries.ListAllTasks(ctx, req)
}
