package query

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/m7medvision/go-clean-template/internal/entity"
	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	taskrepo "github.com/m7medvision/go-clean-template/internal/repo/task"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/flags"
)

// ListTasks lists one page of UserID's tasks, of Status when it is set, newest first.
type ListTasks struct {
	cqrs.Query[entity.List[mongotask.TaskWithAttributes]]
	entity.Page

	UserID string
	Status *taskentity.TaskStatus
	Search string
}

func (q ListTasks) Validate() error { return validateList(q.Status, q.Search, q.Page) }

type ListTasksHandler struct {
	Tasks      taskrepo.TaskReadModel
	Attributes taskrepo.TaskAttributesStore
	Flags      *flags.Client
}

func (h ListTasksHandler) Handle(ctx context.Context, q ListTasks) (entity.List[mongotask.TaskWithAttributes], error) {
	tasks, err := h.Tasks.List(ctx, q.UserID, q.Status, strings.TrimSpace(q.Search), q.Page)
	if err != nil {
		return entity.List[mongotask.TaskWithAttributes]{}, fmt.Errorf("ListTasks - h.Tasks.List: %w", err)
	}

	return withAttributes(ctx, h.Attributes, tasks, attributesOn(ctx, h.Flags, q.UserID), "ListTasks")
}

func withAttributes(
	ctx context.Context, store taskrepo.TaskAttributesStore, tasks entity.List[taskentity.Task], on bool, op string,
) (entity.List[mongotask.TaskWithAttributes], error) {
	if !on {
		items := make([]mongotask.TaskWithAttributes, len(tasks.Items))
		for i := range tasks.Items {
			items[i] = mongotask.TaskWithAttributes{Task: tasks.Items[i]}
		}

		return entity.List[mongotask.TaskWithAttributes]{Items: items, Total: tasks.Total}, nil
	}

	ids := make([]string, len(tasks.Items))
	for i := range tasks.Items {
		ids[i] = tasks.Items[i].ID
	}

	attrs, err := store.GetMany(ctx, ids)
	if err != nil {
		return entity.List[mongotask.TaskWithAttributes]{}, fmt.Errorf("%s - store.GetMany: %w", op, err)
	}

	items := make([]mongotask.TaskWithAttributes, len(tasks.Items))
	for i := range tasks.Items {
		items[i] = mongotask.TaskWithAttributes{Task: tasks.Items[i], Attributes: attrs[tasks.Items[i].ID]}
	}

	return entity.List[mongotask.TaskWithAttributes]{Items: items, Total: tasks.Total}, nil
}

func validateList(status *taskentity.TaskStatus, search string, page entity.Page) error {
	if status != nil {
		if err := taskentity.ValidateTaskStatus(*status); err != nil {
			return err
		}
	}

	if utf8.RuneCountInString(strings.TrimSpace(search)) > taskentity.MaxTaskTitleLen {
		return taskentity.ErrInvalidTaskSearch
	}

	return page.Validate()
}

func attributesOn(ctx context.Context, ff *flags.Client, userID string) bool {
	f := flagentity.FlagTaskAttributes()

	return ff.Bool(ctx, f.Key, f.Default, userID)
}
