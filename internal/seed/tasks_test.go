package seed_test

import (
	"testing"

	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	taskfactory "github.com/m7medvision/go-clean-template/internal/factory/task"
	"github.com/m7medvision/go-clean-template/internal/seed"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryUserGetsTasksInEveryStatus(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	all := f.tasks.all()
	require.Len(t, all, _accounts*_tasksPerUser)

	statuses := map[taskentity.TaskStatus]int{}
	for _, task := range all {
		statuses[task.Status]++
	}

	for _, status := range taskentity.TaskStatuses() {
		assert.Positive(t, statuses[status], "no task is %s", status)
	}
}

func TestEachUsersTasksHaveDistinctTitles(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	byUser := map[string]map[string]int{}
	for _, task := range f.tasks.all() {
		if byUser[task.UserID] == nil {
			byUser[task.UserID] = map[string]int{}
		}

		byUser[task.UserID][task.Title]++
		assert.NotContains(t, task.Title, ".")
	}

	for userID, titles := range byUser {
		assert.Len(t, titles, _tasksPerUser, "user %s", userID)
	}
}

func TestAboutHalfTheTasksHaveAttributes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	total := len(f.tasks.all())
	described := f.attrs.all()

	assert.Len(t, described, f.attrs.patches)
	assert.Greater(t, len(described), total/_share, "fewer than a quarter of the tasks have attributes")
	assert.Less(t, len(described), total-total/_share, "more than three quarters of the tasks have attributes")

	for taskID, attrs := range described {
		require.NotNil(t, attrs.Priority, "%s has no priority", taskID)
		require.NotNil(t, attrs.Estimate, "%s has no estimate", taskID)
		assert.NotEmpty(t, attrs.Labels, "%s has no labels", taskID)

		for _, label := range attrs.Labels {
			assert.Contains(t, taskfactory.Labels(), label, "%s label %q", taskID, label)
		}
	}
}
