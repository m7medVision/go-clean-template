package command_test

import (
	"context"
	"testing"

	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransitionTaskRecordsTaskTransitioned(t *testing.T) {
	t.Parallel()

	store := givenTask(t)
	h := command.TransitionTaskHandler{Store: store, Now: now}

	written, err := h.Handle(context.Background(),
		command.TransitionTask{UserID: owner, TaskID: taskID, Status: taskentity.TaskStatusInProgress})

	require.NoError(t, err)
	assert.Equal(t, taskID, written.ID)
	assert.Equal(t, []entity.Event{taskentity.TaskTransitioned{
		TaskID: taskID, From: taskentity.TaskStatusTodo, To: taskentity.TaskStatusInProgress, At: now(),
	}}, appended(store))
}
