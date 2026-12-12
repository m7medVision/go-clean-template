// Package command registers the task REST commands.
package command

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/task/api"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Mount registers the task commands.
func Mount(h *httpapi.Handler, api huma.API) {
	createTask(h, api)
	updateTask(h, api)
	transitionTask(h, api)
	deleteTask(h, api)
	updateTaskAttributes(h, api)
}

func createTask(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-task",
		Summary:       "Create task",
		Description:   "Create a new task for the current user",
		Method:        http.MethodPost,
		Path:          "/v1/tasks",
		Tags:          []string{httpapi.Tag},
		Security:      []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		DefaultStatus: http.StatusCreated,
		Errors:        apierr.CommandErrors(http.StatusUnauthorized),
	}, func(ctx context.Context, input *httpapi.CreateTaskInput) (*httpapi.TaskOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		written, err := cqrs.SendCommand(ctx, h.Cmds, command.CreateTask{
			UserID: userID, Title: input.Body.Title, Description: input.Body.Description,
		})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "createTask")
		}

		task, err := h.ReadBack(ctx, userID, written.ID)
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "createTask")
		}

		return &httpapi.TaskOutput{Body: task}, nil
	})
}

func updateTask(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "update-task",
		Summary:     "Update task",
		Description: "Update task title and description",
		Method:      http.MethodPut,
		Path:        "/v1/tasks/{id}",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.CommandErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound),
	}, func(ctx context.Context, input *httpapi.UpdateTaskInput) (*httpapi.TaskOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		_, err := cqrs.SendCommand(ctx, h.Cmds, command.UpdateTask{
			UserID: userID, TaskID: input.ID, Title: input.Body.Title, Description: input.Body.Description,
		})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "updateTask")
		}

		task, err := h.ReadBack(ctx, userID, input.ID)
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "updateTask")
		}

		return &httpapi.TaskOutput{Body: task}, nil
	})
}

func transitionTask(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "transition-task",
		Summary:     "Transition task status",
		Description: "Change task status (todo -> in_progress -> done, or in_progress -> todo)",
		Method:      http.MethodPatch,
		Path:        "/v1/tasks/{id}/status",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.CommandErrors(http.StatusUnauthorized, http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound),
	}, func(ctx context.Context, input *httpapi.TransitionTaskInput) (*httpapi.TaskOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		_, err := cqrs.SendCommand(ctx, h.Cmds, command.TransitionTask{
			UserID: userID, TaskID: input.ID, Status: input.Body.Status,
		})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "transitionTask")
		}

		task, err := h.ReadBack(ctx, userID, input.ID)
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "transitionTask")
		}

		return &httpapi.TaskOutput{Body: task}, nil
	})
}

func deleteTask(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "delete-task",
		Summary:       "Delete task",
		Description:   "Delete a task by ID",
		Method:        http.MethodDelete,
		Path:          "/v1/tasks/{id}",
		Tags:          []string{httpapi.Tag},
		Security:      []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		DefaultStatus: http.StatusNoContent,
		Errors:        apierr.CommandErrors(http.StatusUnauthorized, http.StatusNotFound),
	}, func(ctx context.Context, input *httpapi.TaskPathInput) (*struct{}, error) {
		userID := authn.MustCaller(ctx).UserID

		_, err := cqrs.SendCommand(ctx, h.Cmds, command.DeleteTask{UserID: userID, TaskID: input.ID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "deleteTask")
		}

		return &struct{}{}, nil
	})
}

func updateTaskAttributes(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "update-task-attributes",
		Summary:     "Update task attributes",
		Description: "Set or clear a task's attributes: a field left out stays as it is, null clears it",
		Method:      http.MethodPatch,
		Path:        "/v1/tasks/{id}/attributes",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.CommandErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound),
	}, func(ctx context.Context, input *httpapi.UpdateTaskAttributesInput) (*httpapi.TaskOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		_, err := cqrs.SendCommand(ctx, h.Cmds, command.SetTaskAttributes{
			UserID: userID, TaskID: input.ID, Patch: input.Body.Patch(),
		})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "updateTaskAttributes")
		}

		task, err := h.ReadBack(ctx, userID, input.ID)
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "updateTaskAttributes")
		}

		return &httpapi.TaskOutput{Body: task}, nil
	})
}
