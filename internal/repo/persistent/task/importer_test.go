package task_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/task"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEachTaskRowBecomesAStreamHoldingTaskImported(t *testing.T) {
	t.Parallel()

	owner := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	first := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1")
	second := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2")

	imports := task.ImportsFrom([]*models.Task{
		{ID: first, UserID: owner, Title: "t1", Status: taskentity.TaskStatusDone, CreatedAt: at(), UpdatedAt: at()},
		{ID: second, UserID: owner, Title: "t2", Status: taskentity.TaskStatusDone, CreatedAt: at(), UpdatedAt: at()},
	})
	require.Len(t, imports, 2)

	for i, row := range []struct {
		id    uuid.UUID
		title string
	}{{first, "t1"}, {second, "t2"}} {
		assert.Equal(t, taskentity.TaskStreamID(row.id.String()), imports[i].Aggregate.StreamID())
		assert.Equal(t, []entity.Event{taskentity.TaskImported{
			TaskID: row.id.String(), UserID: owner.String(), Title: row.title, Status: taskentity.TaskStatusDone,
			CreatedAt: at(), UpdatedAt: at(),
		}}, imports[i].Aggregate.Pending())
		assert.Empty(t, imports[i].Claims)
	}
}
