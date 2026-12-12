// Package query holds the task domain's queries, one file each, with their handlers. They read
// only the task read model.
package query

import (
	"context"
	"fmt"

	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskrepo "github.com/m7medvision/go-clean-template/internal/repo/task"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/flags"
)

// GetTask reads UserID's task: task.ErrTaskNotFound when there is none, task.ErrTaskForbidden
// when it is another user's.
type GetTask struct {
	cqrs.Query[mongotask.TaskWithAttributes]

	UserID string
	TaskID string
}

type GetTaskHandler struct {
	Tasks      taskrepo.TaskReadModel
	Attributes taskrepo.TaskAttributesStore
	Flags      *flags.Client
}

func (h GetTaskHandler) Handle(ctx context.Context, q GetTask) (mongotask.TaskWithAttributes, error) {
	task, err := h.Tasks.Get(ctx, q.TaskID)
	if err != nil {
		return mongotask.TaskWithAttributes{}, fmt.Errorf("GetTask - h.Tasks.Get: %w", err)
	}

	if err = task.ReadableBy(q.UserID); err != nil {
		return mongotask.TaskWithAttributes{}, fmt.Errorf("GetTask: %w", err)
	}

	if !attributesOn(ctx, h.Flags, q.UserID) {
		return mongotask.TaskWithAttributes{Task: task}, nil
	}

	attrs, err := h.Attributes.Get(ctx, q.TaskID)
	if err != nil {
		return mongotask.TaskWithAttributes{}, fmt.Errorf("GetTask - h.Attributes.Get: %w", err)
	}

	return mongotask.TaskWithAttributes{Task: task, Attributes: attrs}, nil
}
