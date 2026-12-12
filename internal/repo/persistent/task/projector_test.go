package task_test

import (
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/task"
	"github.com/stretchr/testify/require"
)

func at() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }

func TestTheTaskProjectorHasACaseForEveryEventItHandles(t *testing.T) {
	t.Parallel()

	for _, e := range task.NewProjector(nil).Handles() {
		require.NotErrorIs(t, task.ApplyTask(e), entity.ErrUnhandledEvent, e.EventType())
	}

	require.ErrorIs(t, task.ApplyTask(userentity.UserRegistered{}), entity.ErrUnhandledEvent)
}
