package query

import (
	"context"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/middleware"
	"github.com/m7medvision/go-clean-template/internal/controller/graphql/model"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
)

func (q Query) Tasks(ctx context.Context, status *taskentity.TaskStatus, limit, offset int) (*model.TaskList, error) {
	caller, err := middleware.Caller(ctx)
	if err != nil {
		return nil, err
	}

	return page(ctx, q, query.ListTasks{UserID: caller.UserID, Status: status, Limit: limit, Offset: offset}, "tasks")
}
