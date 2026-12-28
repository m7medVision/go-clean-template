package task_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/task"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The read model is exercised against a real database; the test skips itself without PG_URL.
func readModel(t *testing.T) (context.Context, *antdb.DB, uuid.UUID) {
	t.Helper()

	url := os.Getenv("PG_URL")
	if url == "" {
		t.Skip("PG_URL is not set")
	}

	ctx := t.Context()

	db, err := antdb.Open(ctx, url, 5)
	require.NoError(t, err)

	t.Cleanup(db.Close)
	require.NoError(t, db.Context(ctx).EnsureCreated(ctx))

	return ctx, db, uuid.New()
}

func store(t *testing.T, db *antdb.DB, userID uuid.UUID, status taskentity.TaskStatus, at time.Time) taskentity.Task {
	t.Helper()

	return storeTitled(t, db, userID, status, at, "task-"+uuid.NewString(), "description")
}

func storeTitled(
	t *testing.T, db *antdb.DB, userID uuid.UUID, status taskentity.TaskStatus, at time.Time, title, description string,
) taskentity.Task {
	t.Helper()

	ctx := t.Context()
	at = at.UTC().Truncate(time.Microsecond)

	row := models.Task{
		ID:          uuid.New(),
		UserID:      userID,
		Title:       title,
		Description: &description,
		Status:      status,
		CreatedAt:   at,
		UpdatedAt:   at,
	}

	require.NoError(t, db.Context(ctx).Tasks.Insert(ctx, &row))

	return taskentity.Task{
		ID:          row.ID.String(),
		UserID:      userID.String(),
		Title:       row.Title,
		Description: description,
		Status:      status,
		CreatedAt:   at,
		UpdatedAt:   at,
	}
}

func TestGetReadsTheTask(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	want := store(t, db, userID, taskentity.TaskStatusTodo, time.Now().UTC())

	got, err := task.NewReadModel(db).Get(ctx, want.ID)

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestGetOfATaskThatIsNotThereIsNotFound(t *testing.T) {
	t.Parallel()

	ctx, db, _ := readModel(t)

	_, err := task.NewReadModel(db).Get(ctx, uuid.NewString())

	require.ErrorIs(t, err, taskentity.ErrTaskNotFound)
}

func TestListReadsTheUsersTasksNewestFirst(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	other := uuid.New()
	at := time.Now().UTC()

	older := store(t, db, userID, taskentity.TaskStatusTodo, at.Add(-time.Hour))
	newer := store(t, db, userID, taskentity.TaskStatusDone, at)
	store(t, db, other, taskentity.TaskStatusTodo, at)

	got, err := task.NewReadModel(db).List(ctx, userID.String(), nil, "", entity.Page{})

	require.NoError(t, err)
	assert.Equal(t, 2, got.Total)
	assert.Equal(t, []taskentity.Task{newer, older}, got.Items)
}

func TestListReadsOnlyTheTasksOfTheStatus(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	store(t, db, userID, taskentity.TaskStatusTodo, at)
	done := store(t, db, userID, taskentity.TaskStatusDone, at)

	status := taskentity.TaskStatusDone

	got, err := task.NewReadModel(db).List(ctx, userID.String(), &status, "", entity.Page{})

	require.NoError(t, err)
	assert.Equal(t, 1, got.Total)
	assert.Equal(t, []taskentity.Task{done}, got.Items)
}

func TestListReadsOnePage(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	store(t, db, userID, taskentity.TaskStatusTodo, at.Add(-2*time.Hour))
	middle := store(t, db, userID, taskentity.TaskStatusTodo, at.Add(-time.Hour))
	store(t, db, userID, taskentity.TaskStatusTodo, at)

	got, err := task.NewReadModel(db).List(ctx, userID.String(), nil, "", entity.Page{Limit: 1, Offset: 1})

	require.NoError(t, err)
	assert.Equal(t, 3, got.Total)
	assert.Equal(t, []taskentity.Task{middle}, got.Items)
}

func TestListAllReadsEveryUsersTasks(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	store(t, db, userID, taskentity.TaskStatusTodo, at)
	store(t, db, uuid.New(), taskentity.TaskStatusTodo, at)

	got, err := task.NewReadModel(db).ListAll(ctx, nil, "", entity.Page{})

	require.NoError(t, err)
	assert.GreaterOrEqual(t, got.Total, 2)
}

func TestListFindsATaskByTitleAcrossPages(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	storeTitled(t, db, userID, taskentity.TaskStatusTodo, at, "Write the spec", "first")
	wanted := storeTitled(t, db, userID, taskentity.TaskStatusTodo, at.Add(-time.Hour), "Retire outdated life", "second")
	storeTitled(t, db, uuid.New(), taskentity.TaskStatusTodo, at, "Retire outdated life", "other user")

	got, err := task.NewReadModel(db).List(ctx, userID.String(), nil, "retire outdated", entity.Page{Limit: 1})

	require.NoError(t, err)
	assert.Equal(t, 1, got.Total)
	assert.Equal(t, []taskentity.Task{wanted}, got.Items)
}

func TestListFindsATaskByDescription(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	wanted := storeTitled(t, db, userID, taskentity.TaskStatusTodo, at, "Other", "needs a review")
	storeTitled(t, db, userID, taskentity.TaskStatusTodo, at.Add(-time.Minute), "Write the spec", "plain")

	got, err := task.NewReadModel(db).List(ctx, userID.String(), nil, "review", entity.Page{})

	require.NoError(t, err)
	assert.Equal(t, 1, got.Total)
	assert.Equal(t, []taskentity.Task{wanted}, got.Items)
}

func TestListTreatsSearchWildcardsAsText(t *testing.T) {
	t.Parallel()

	ctx, db, userID := readModel(t)
	at := time.Now().UTC()

	wanted := storeTitled(t, db, userID, taskentity.TaskStatusTodo, at, "Percent 100%", "plain")
	storeTitled(t, db, userID, taskentity.TaskStatusTodo, at.Add(-time.Minute), "Other", "plain")

	got, err := task.NewReadModel(db).List(ctx, userID.String(), nil, "100%", entity.Page{})

	require.NoError(t, err)
	assert.Equal(t, 1, got.Total)
	assert.Equal(t, []taskentity.Task{wanted}, got.Items)
}
