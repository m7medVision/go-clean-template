package command

import (
	"context"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/entity"
	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskrepo "github.com/m7medvision/go-clean-template/internal/repo/task"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/flags"
)

// SetTaskAttributes patches the attributes of UserID's task. It is the one command that writes
// without an aggregate: attributes live in their own store, with no events, so it records none and
// the wait step does not wait.
type SetTaskAttributes struct {
	cqrs.Command[entity.Written]

	UserID string
	TaskID string
	Patch  mongotask.AttributesPatch
}

//nolint:gocritic // the buses pass every message by value
func (c SetTaskAttributes) ActorID() string { return c.UserID }

//nolint:gocritic // the buses pass every message by value
func (c SetTaskAttributes) Validate() error { return c.Patch.Validate() }

type SetTaskAttributesHandler struct {
	Tasks      taskrepo.TaskReadModel
	Attributes taskrepo.TaskAttributesStore
	Flags      *flags.Client
}

//nolint:gocritic // the buses pass every message by value
func (h SetTaskAttributesHandler) Handle(ctx context.Context, cmd SetTaskAttributes) (entity.Written, error) {
	if f := flagentity.FlagTaskAttributes(); !h.Flags.Bool(ctx, f.Key, f.Default, cmd.UserID) {
		return entity.Written{}, fmt.Errorf("SetTaskAttributes: %w", entity.ErrFeatureDisabled)
	}

	task, err := h.Tasks.Get(ctx, cmd.TaskID)
	if err != nil {
		return entity.Written{}, fmt.Errorf("SetTaskAttributes - h.Tasks.Get: %w", err)
	}

	if err = task.ReadableBy(cmd.UserID); err != nil {
		return entity.Written{}, fmt.Errorf("SetTaskAttributes: %w", err)
	}

	if err = h.Attributes.Patch(ctx, cmd.TaskID, cmd.Patch); err != nil {
		return entity.Written{}, fmt.Errorf("SetTaskAttributes - h.Attributes.Patch: %w", err)
	}

	return entity.Written{ID: cmd.TaskID}, nil
}
