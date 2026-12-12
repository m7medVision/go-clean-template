// Package command is the task gRPC commands.
package command

import (
	"context"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/task/api"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler serves the task commands. The server embeds it.
type Handler struct {
	*api.Handler
}

func (h *Handler) CreateTask(ctx context.Context, req *v1.CreateTaskRequest) (*v1.TaskResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	written, err := cqrs.SendCommand(ctx, h.Cmds, command.CreateTask{
		UserID: userID, Title: req.GetTitle(), Description: req.GetDescription(),
	})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "CreateTask")
	}

	resp, err := h.ReadBack(ctx, userID, written.ID)
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "CreateTask")
	}

	return resp, nil
}

func (h *Handler) UpdateTask(ctx context.Context, req *v1.UpdateTaskRequest) (*v1.TaskResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	_, err := cqrs.SendCommand(ctx, h.Cmds, command.UpdateTask{
		UserID: userID, TaskID: req.GetId(), Title: req.GetTitle(), Description: req.GetDescription(),
	})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "UpdateTask")
	}

	resp, err := h.ReadBack(ctx, userID, req.GetId())
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "UpdateTask")
	}

	return resp, nil
}

func (h *Handler) TransitionTask(ctx context.Context, req *v1.TransitionTaskRequest) (*v1.TaskResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	_, err := cqrs.SendCommand(ctx, h.Cmds, command.TransitionTask{
		UserID: userID, TaskID: req.GetId(), Status: taskentity.TaskStatus(req.GetStatus()),
	})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "TransitionTask")
	}

	resp, err := h.ReadBack(ctx, userID, req.GetId())
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "TransitionTask")
	}

	return resp, nil
}

func (h *Handler) DeleteTask(ctx context.Context, req *v1.DeleteTaskRequest) (*v1.DeleteTaskResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	_, err := cqrs.SendCommand(ctx, h.Cmds, command.DeleteTask{UserID: userID, TaskID: req.GetId()})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "DeleteTask")
	}

	return &v1.DeleteTaskResponse{}, nil
}

func (h *Handler) UpdateTaskAttributes(ctx context.Context, req *v1.UpdateTaskAttributesRequest) (*v1.TaskResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	patch, err := attributesPatch(req)
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "UpdateTaskAttributes")
	}

	_, err = cqrs.SendCommand(ctx, h.Cmds, command.SetTaskAttributes{UserID: userID, TaskID: req.GetId(), Patch: patch})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "UpdateTaskAttributes")
	}

	resp, err := h.ReadBack(ctx, userID, req.GetId())
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "UpdateTaskAttributes")
	}

	return resp, nil
}

func attributesPatch(req *v1.UpdateTaskAttributesRequest) (mongotask.AttributesPatch, error) {
	var patch mongotask.AttributesPatch

	a := req.GetAttributes()

	for _, path := range req.GetUpdateMask().GetPaths() {
		switch path {
		case "priority":
			patch.Priority = mongotask.Field[mongotask.Priority]{Set: true}
			if a.Priority != nil {
				patch.Priority.Value = new(mongotask.Priority(a.GetPriority()))
			}
		case "estimate":
			patch.Estimate = mongotask.Field[float64]{Set: true, Value: a.Estimate}
		case "labels":
			patch.Labels = mongotask.Field[[]string]{Set: true}
			if len(a.GetLabels()) > 0 {
				patch.Labels.Value = new(a.GetLabels())
			}
		default:
			return mongotask.AttributesPatch{}, taskentity.ErrUnknownTaskAttribute
		}
	}

	return patch, nil
}
