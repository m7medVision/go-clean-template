package command_test

import (
	"context"
	"testing"

	"github.com/m7medvision/go-clean-template/internal/entity"
	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/repomock"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/pkg/flags/flagstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestSetTaskAttributes(t *testing.T) {
	t.Parallel()

	patch := mongotask.AttributesPatch{Priority: mongotask.SetTo(mongotask.PriorityHigh)}

	tests := []struct {
		name    string
		task    taskentity.Task
		getErr  error
		patches bool
		want    error
	}{
		{"written", taskentity.Task{ID: taskID, UserID: owner}, nil, true, nil},
		{"not found", taskentity.Task{}, taskentity.ErrTaskNotFound, false, taskentity.ErrTaskNotFound},
		{"another user's task", taskentity.Task{ID: taskID, UserID: "someone-else"}, nil, false, taskentity.ErrTaskForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			tasks := repomock.NewMockTaskReadModel(ctrl)
			tasks.EXPECT().Get(gomock.Any(), taskID).Return(tt.task, tt.getErr)

			attrs := repomock.NewMockTaskAttributesStore(ctrl)
			if tt.patches {
				attrs.EXPECT().Patch(gomock.Any(), taskID, patch).Return(nil)
			}

			written, err := command.SetTaskAttributesHandler{Tasks: tasks, Attributes: attrs, Flags: flagstest.New(t, nil)}.
				Handle(context.Background(), command.SetTaskAttributes{UserID: owner, TaskID: taskID, Patch: patch})

			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, entity.Written{ID: taskID}, written)
		})
	}
}

func TestSetTaskAttributesIsNotFoundWhileTheFlagIsOff(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	h := command.SetTaskAttributesHandler{
		Tasks:      repomock.NewMockTaskReadModel(ctrl),
		Attributes: repomock.NewMockTaskAttributesStore(ctrl),
		Flags:      flagstest.New(t, map[string]bool{flagentity.FlagTaskAttributes().Key: false}),
	}

	_, err := h.Handle(context.Background(), command.SetTaskAttributes{UserID: owner, TaskID: taskID})

	require.ErrorIs(t, err, entity.ErrFeatureDisabled)
	assert.Equal(t, entity.KindNotFound, entity.KindOf(err))
}

func TestSetTaskAttributesValidatesThePatch(t *testing.T) {
	t.Parallel()

	cmd := command.SetTaskAttributes{Patch: mongotask.AttributesPatch{Estimate: mongotask.SetTo(0.1)}}
	assert.ErrorIs(t, cmd.Validate(), taskentity.ErrInvalidTaskEstimate)
}
