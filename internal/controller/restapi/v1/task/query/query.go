// Package query registers the task REST queries.
package query

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/task/api"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
)

// Mount registers the task queries.
func Mount(h *httpapi.Handler, api huma.API) {
	listTasks(h, api)
	listAllTasks(h, api)
	getTask(h, api)
}

func listTasks(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-tasks",
		Summary:     "List tasks",
		Description: "List tasks for the current user with optional filtering",
		Method:      http.MethodGet,
		Path:        "/v1/tasks",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized),
	}, func(ctx context.Context, input *httpapi.ListTasksInput) (*httpapi.ListTasksOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		return httpapi.ListPage(ctx, h, query.ListTasks{
			UserID: userID, Status: taskentity.TaskStatusFilter(input.Status), Search: input.Search,
			Limit: input.Limit, Offset: input.Offset,
		}, "listTasks")
	})
}

func listAllTasks(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-all-tasks",
		Summary:     "List every user's tasks",
		Description: "List tasks across all users with optional filtering. Requires the admin role.",
		Method:      http.MethodGet,
		Path:        "/v1/admin/tasks",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized, http.StatusForbidden),
	}, func(ctx context.Context, input *httpapi.ListTasksInput) (*httpapi.ListTasksOutput, error) {
		return httpapi.ListPage(ctx, h, query.ListAllTasks{
			Principal: authn.MustCaller(ctx).Principal, Status: taskentity.TaskStatusFilter(input.Status),
			Search: &input.Search, Limit: input.Limit, Offset: input.Offset,
		}, "listAllTasks")
	})
}

func getTask(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-task",
		Summary:     "Get task",
		Description: "Get a task by ID",
		Method:      http.MethodGet,
		Path:        "/v1/tasks/{id}",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound),
	}, func(ctx context.Context, input *httpapi.TaskPathInput) (*httpapi.TaskOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		task, err := h.ReadBack(ctx, userID, input.ID)
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "getTask")
		}

		return &httpapi.TaskOutput{Body: task}, nil
	})
}
