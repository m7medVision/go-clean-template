package query

import (
	"context"
	"fmt"
	"strings"

	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	taskrepo "github.com/m7medvision/go-clean-template/internal/repo/task"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/flags"
)

// ListAllTasks lists every user's tasks, as ListTasks pages them. Only a caller holding
// entity.RoleAdmin may send it: the query bus's authorize step stops anyone else with
// entity.ErrAdminRequired.
type ListAllTasks struct {
	cqrs.Query[entity.List[mongotask.TaskWithAttributes]]
	entity.Page

	Principal entity.Principal
	Status    *taskentity.TaskStatus
	Search    *string
}

func (ListAllTasks) AdminOnly() {}

func (q ListAllTasks) Caller() entity.Principal { return q.Principal }

func (q ListAllTasks) Validate() error { return validateList(q.Status, q.term(), q.Page) }

type ListAllTasksHandler struct {
	Tasks      taskrepo.TaskReadModel
	Attributes taskrepo.TaskAttributesStore
	Flags      *flags.Client
}

func (h ListAllTasksHandler) Handle(ctx context.Context, q ListAllTasks) (entity.List[mongotask.TaskWithAttributes], error) {
	tasks, err := h.Tasks.ListAll(ctx, q.Status, q.term(), q.Page)
	if err != nil {
		return entity.List[mongotask.TaskWithAttributes]{}, fmt.Errorf("ListAllTasks - h.Tasks.ListAll: %w", err)
	}

	return withAttributes(ctx, h.Attributes, tasks, attributesOn(ctx, h.Flags, q.Principal.UserID), "ListAllTasks")
}

func (q ListAllTasks) term() string {
	if q.Search == nil {
		return ""
	}

	return strings.TrimSpace(*q.Search)
}
