package task_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_owner  = "user-1"
	_other  = "user-2"
	_taskID = "task-1"
)

// createdAt and laterAt are when the tests' task is created and when it next changes.
func createdAt() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }
func laterAt() time.Time   { return createdAt().Add(time.Hour) }

// givenTask is a task rebuilt from events, the way the store loads one.
func givenTask(events ...entity.Event) *taskentity.TaskAggregate {
	t := &taskentity.TaskAggregate{}
	entity.Replay(t, len(events), events...)

	return t
}

func created() taskentity.TaskCreated {
	return taskentity.TaskCreated{TaskID: _taskID, UserID: _owner, Title: "Write", Description: "the spec", At: createdAt()}
}

func TestNewTaskAggregateRecordsTaskCreated(t *testing.T) {
	t.Parallel()

	task := taskentity.NewTaskAggregate(_taskID, _owner, "Write", "the spec", createdAt())

	assert.Equal(t, []entity.Event{created()}, task.Pending())
	assert.Equal(t, "task-"+_taskID, task.StreamID())
	assert.Equal(t, _taskID, task.ID())
}

func TestTaskAggregateUpdateByItsOwner(t *testing.T) {
	t.Parallel()

	task := givenTask(created())

	require.NoError(t, task.Update(_owner, "Edit", "the plan", laterAt()))

	assert.Equal(t, []entity.Event{
		taskentity.TaskUpdated{TaskID: _taskID, Title: "Edit", Description: "the plan", At: laterAt()},
	}, task.Pending())
}

func TestTaskAggregateRefusesAnotherUser(t *testing.T) {
	t.Parallel()

	task := givenTask(created())

	require.ErrorIs(t, task.Update(_other, "x", "y", laterAt()), taskentity.ErrTaskForbidden)
	require.ErrorIs(t, task.Transition(_other, taskentity.TaskStatusInProgress, laterAt()), taskentity.ErrTaskForbidden)
	require.ErrorIs(t, task.Delete(_other, laterAt()), taskentity.ErrTaskNotFound, "a delete never tells a stranger the task exists")
	assert.Empty(t, task.Pending())
}

func TestTaskAggregateTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		from    taskentity.TaskStatus
		to      taskentity.TaskStatus
		allowed bool
	}{
		{"todo to in_progress", taskentity.TaskStatusTodo, taskentity.TaskStatusInProgress, true},
		{"in_progress to done", taskentity.TaskStatusInProgress, taskentity.TaskStatusDone, true},
		{"in_progress to todo", taskentity.TaskStatusInProgress, taskentity.TaskStatusTodo, true},
		{"todo to done", taskentity.TaskStatusTodo, taskentity.TaskStatusDone, false},
		{"done to todo", taskentity.TaskStatusDone, taskentity.TaskStatusTodo, false},
		{"done to in_progress", taskentity.TaskStatusDone, taskentity.TaskStatusInProgress, false},
		{"todo to todo", taskentity.TaskStatusTodo, taskentity.TaskStatusTodo, false},
		{"to an unknown status", taskentity.TaskStatusTodo, taskentity.TaskStatus("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			task := givenTask(taskentity.TaskImported{
				TaskID: _taskID, UserID: _owner, Title: "t", Status: tt.from, CreatedAt: createdAt(), UpdatedAt: createdAt(),
			})

			err := task.Transition(_owner, tt.to, laterAt())

			if !tt.allowed {
				require.ErrorIs(t, err, taskentity.ErrInvalidTransition)
				assert.Empty(t, task.Pending())

				return
			}

			require.NoError(t, err)
			assert.Equal(t, []entity.Event{
				taskentity.TaskTransitioned{TaskID: _taskID, From: tt.from, To: tt.to, At: laterAt()},
			}, task.Pending())
		})
	}
}

func TestTaskAggregateDelete(t *testing.T) {
	t.Parallel()

	task := givenTask(created())

	require.NoError(t, task.Delete(_owner, laterAt()))
	assert.Equal(t, []entity.Event{taskentity.TaskDeleted{TaskID: _taskID, At: laterAt()}}, task.Pending())
}

func TestADeletedTaskIsNotFound(t *testing.T) {
	t.Parallel()

	task := givenTask(created(), taskentity.TaskDeleted{TaskID: _taskID, At: laterAt()})

	require.ErrorIs(t, task.Update(_owner, "x", "y", laterAt()), taskentity.ErrTaskNotFound)
	require.ErrorIs(t, task.Transition(_owner, taskentity.TaskStatusInProgress, laterAt()), taskentity.ErrTaskNotFound)
	require.ErrorIs(t, task.Delete(_owner, laterAt()), taskentity.ErrTaskNotFound)
}

func TestAnImportedTaskKeepsItsOwnerAndStatus(t *testing.T) {
	t.Parallel()

	task := givenTask(taskentity.TaskImported{
		TaskID: _taskID, UserID: _owner, Title: "Old", Description: "row",
		Status: taskentity.TaskStatusDone, CreatedAt: createdAt(), UpdatedAt: laterAt(),
	})

	require.ErrorIs(t, task.Update(_other, "x", "y", laterAt()), taskentity.ErrTaskForbidden)
	require.ErrorIs(t, task.Transition(_owner, taskentity.TaskStatusTodo, laterAt()), taskentity.ErrInvalidTransition)
}

func TestTaskAggregateSnapshotRestoresTheSameTask(t *testing.T) {
	t.Parallel()

	task := givenTask(created(), taskentity.TaskTransitioned{
		TaskID: _taskID, From: taskentity.TaskStatusTodo, To: taskentity.TaskStatusInProgress, At: laterAt(),
	})

	data, err := json.Marshal(task.Snapshot())
	require.NoError(t, err)

	restored := &taskentity.TaskAggregate{}
	require.NoError(t, restored.RestoreSnapshot(data))
	assert.Equal(t, task.StreamID(), restored.StreamID())
	require.ErrorIs(t, restored.Update(_other, "x", "y", laterAt()), taskentity.ErrTaskForbidden)
	require.NoError(t, restored.Transition(_owner, taskentity.TaskStatusDone, laterAt()), "in progress moves to done")
}

// A snapshot stored before the aggregate kept its own state held the whole task; it still loads.
func TestATaskSnapshotOfTheFirstShapeStillLoads(t *testing.T) {
	t.Parallel()

	restored := &taskentity.TaskAggregate{}
	require.NoError(t, restored.RestoreSnapshot([]byte(`{"task":{"id":"task-1","user_id":"user-1","title":"Write",
		"description":"","status":"in_progress","created_at":"2026-01-01T09:00:00Z","updated_at":"2026-01-01T09:00:00Z"},
		"deleted":false}`)))

	assert.Equal(t, taskentity.TaskStreamID(_taskID), restored.StreamID())
	require.NoError(t, restored.Transition(_owner, taskentity.TaskStatusDone, laterAt()))
}
