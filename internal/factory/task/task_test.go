package task_test

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/factory/task"
	"github.com/m7medvision/go-clean-template/internal/repo/memstore"
	"github.com/m7medvision/go-clean-template/internal/repo/repomock"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/m7medvision/go-clean-template/pkg/flags/flagstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const (
	_owner  = "user-1"
	_taskID = "task-1"
	_seeds  = 20
	_draws  = 50
	_labels = 3
)

func TestEveryTaskIsValid(t *testing.T) {
	t.Parallel()

	for seed := uint64(1); seed <= _seeds; seed++ {
		f := task.Task(factory.NewFaker(seed))

		for range _draws {
			cmd := f.Make(task.OwnedBy(_owner))

			require.NoError(t, taskentity.ValidateTaskText(cmd.Title, cmd.Description), "seed %d", seed)
			assert.Equal(t, _owner, cmd.UserID)
		}
	}
}

func TestTitlesAndDescriptionsStayPaired(t *testing.T) {
	t.Parallel()

	assert.Equal(t, len(task.Titles()), len(task.Descriptions()))
	assert.NotEmpty(t, task.Titles())
}

func TestEveryTaskTitleReadsAsATask(t *testing.T) {
	t.Parallel()

	for seed := uint64(1); seed <= _seeds; seed++ {
		f := task.Task(factory.NewFaker(seed))

		for range _draws {
			cmd := f.Make(task.OwnedBy(_owner))

			assert.Contains(t, task.Titles(), cmd.Title, "seed %d title %q", seed, cmd.Title)
			assert.Contains(t, task.Descriptions(), cmd.Description, "seed %d description %q", seed, cmd.Description)

			i := slices.Index(task.Titles(), cmd.Title)
			require.NotEqual(t, -1, i, "seed %d title %q", seed, cmd.Title)
			assert.Equal(t, task.Descriptions()[i], cmd.Description)
		}
	}
}

func TestEveryAttributesPatchIsValid(t *testing.T) {
	t.Parallel()

	for seed := uint64(1); seed <= _seeds; seed++ {
		f := task.Attributes(factory.NewFaker(seed))

		for range _draws {
			cmd := f.Make(task.ForTask(_owner, _taskID))

			require.NoError(t, cmd.Validate(), "seed %d", seed)
			assert.Equal(t, _owner, cmd.UserID)
			assert.Equal(t, _taskID, cmd.TaskID)

			require.NotNil(t, cmd.Patch.Priority.Value, "seed %d", seed)
			assert.True(t, cmd.Patch.Priority.Value.Valid())

			require.NotNil(t, cmd.Patch.Estimate.Value, "seed %d", seed)
			assert.GreaterOrEqual(t, *cmd.Patch.Estimate.Value, mongotask.MinEstimate)
			assert.LessOrEqual(t, *cmd.Patch.Estimate.Value, float64(mongotask.MaxEstimate))
			assert.Equal(t, math.Round(*cmd.Patch.Estimate.Value*10)/10, *cmd.Patch.Estimate.Value)

			labels := *cmd.Patch.Labels.Value
			assert.LessOrEqual(t, len(labels), _labels)
			assert.Len(t, slices.Compact(slices.Sorted(slices.Values(labels))), len(labels), "no label twice")

			for _, label := range labels {
				assert.Contains(t, task.Labels(), label, "seed %d label %q", seed, label)
			}
		}
	}
}

func TestTaskCreatesThroughTheCommandBus(t *testing.T) {
	t.Parallel()

	var sent command.CreateTask

	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	store := memstore.New(catalog.EventTypes())
	cmds := cqrs.NewCommands(func(ctx context.Context, msg cqrs.Message, next cqrs.Next) (any, error) {
		if cmd, ok := msg.Body.(command.CreateTask); ok {
			sent = cmd
		}

		return next(ctx)
	})
	cqrs.HandleCommand(cmds, command.CreateTaskHandler{Store: store, Now: func() time.Time { return at }})

	written, err := task.Task(factory.NewFaker(1)).Create(t.Context(), cmds, task.OwnedBy(_owner))

	require.NoError(t, err)
	assert.NotEmpty(t, written.ID)
	assert.Equal(t, []entity.Event{taskentity.TaskCreated{
		TaskID: written.ID, UserID: _owner, Title: sent.Title, Description: sent.Description, At: at,
	}}, store.Events(taskentity.TaskStreamID(written.ID)))
}

func TestAttributesPatchThroughTheCommandBus(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	tasks := repomock.NewMockTaskReadModel(ctrl)
	tasks.EXPECT().Get(gomock.Any(), _taskID).Return(taskentity.Task{ID: _taskID, UserID: _owner}, nil)

	var patched mongotask.AttributesPatch

	attrs := repomock.NewMockTaskAttributesStore(ctrl)
	attrs.EXPECT().Patch(gomock.Any(), _taskID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, p mongotask.AttributesPatch) error {
			patched = p

			return nil
		})

	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, command.SetTaskAttributesHandler{Tasks: tasks, Attributes: attrs, Flags: flagstest.New(t, nil)})

	written, err := task.Attributes(factory.NewFaker(1)).Create(t.Context(), cmds, task.ForTask(_owner, _taskID))

	require.NoError(t, err)
	assert.Equal(t, entity.Written{ID: _taskID}, written)
	require.NoError(t, patched.Validate())
	assert.NotNil(t, patched.Priority.Value)
	assert.NotNil(t, patched.Estimate.Value)
	assert.NotEmpty(t, *patched.Labels.Value)
}
