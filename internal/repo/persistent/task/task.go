// Package task implements the task read model on Postgres (the tasks table), the projector that
// writes it from the task events, and the importer that turns rows written before tasks stored
// events into events.
package task

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	taskrepo "github.com/m7medvision/go-clean-template/internal/repo/task"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Repo reads the tasks table. Its queries join the transaction the context carries.
type Repo struct {
	db *antdb.DB
}

func NewReadModel(db *antdb.DB) taskrepo.TaskReadModel {
	return &Repo{db: db}
}

// Get reads the task with taskID. An ID other than a UUID as the app writes them, in lower case,
// names no task, so it is taskentity.ErrTaskNotFound, as it is on the write side, not the error
// tasks.id would raise.
func (r *Repo) Get(ctx context.Context, taskID string) (taskentity.Task, error) {
	id, err := uuid.Parse(taskID)
	if err != nil || id.String() != taskID {
		return taskentity.Task{}, taskentity.ErrTaskNotFound
	}

	row, err := r.db.Context(ctx).Tasks.Find(ctx, id)
	if err != nil {
		if errors.Is(err, ant.ErrNotFound) {
			return taskentity.Task{}, taskentity.ErrTaskNotFound
		}

		return taskentity.Task{}, fmt.Errorf("TaskReadModel - Get - Tasks.Find: %w", err)
	}

	return toEntity(row), nil
}

func (r *Repo) List(
	ctx context.Context, userID string, status *taskentity.TaskStatus, search string, page entity.Page,
) (entity.List[taskentity.Task], error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return entity.List[taskentity.Task]{}, fmt.Errorf("TaskReadModel - List - uuid.Parse: %w", err)
	}

	q := r.db.Context(ctx).Tasks.Where(ant.Eq(&models.Tasks.UserID, id))

	return r.page(ctx, q, status, search, page, "List")
}

func (r *Repo) ListAll(
	ctx context.Context, status *taskentity.TaskStatus, search string, page entity.Page,
) (entity.List[taskentity.Task], error) {
	q := r.db.Context(ctx).Tasks.Query()

	return r.page(ctx, q, status, search, page, "ListAll")
}

// page counts the tasks q reads, then reads one page of them, newest first.
func (r *Repo) page(
	ctx context.Context, q *ant.Query[models.Task], status *taskentity.TaskStatus, search string, page entity.Page, op string,
) (entity.List[taskentity.Task], error) {
	if status != nil {
		q = q.Where(ant.Eq(&models.Tasks.Status, *status))
	}

	if search != "" {
		pattern := containsPattern(search)
		q = q.Where(ant.Or(
			ant.ILike(&models.Tasks.Title, pattern),
			ant.ILike(&models.Tasks.Description, pattern),
		))
	}

	total, err := q.Count(ctx)
	if err != nil {
		return entity.List[taskentity.Task]{}, fmt.Errorf("TaskReadModel - %s - Count: %w", op, err)
	}

	rows, err := q.
		OrderByDesc(&models.Tasks.CreatedAt).
		ThenByDesc(&models.Tasks.ID).
		Limit(page.Size()).
		Offset(page.Offset).
		All(ctx)
	if err != nil {
		return entity.List[taskentity.Task]{}, fmt.Errorf("TaskReadModel - %s - All: %w", op, err)
	}

	return entity.List[taskentity.Task]{Items: tasks(rows), Total: int(total)}, nil
}

func containsPattern(search string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)

	return "%" + escaped + "%"
}

func tasks(rows []*models.Task) []taskentity.Task {
	tasks := make([]taskentity.Task, len(rows))
	for i := range rows {
		tasks[i] = toEntity(rows[i])
	}

	return tasks
}

func toEntity(t *models.Task) taskentity.Task {
	description := ""
	if t.Description != nil {
		description = *t.Description
	}

	return taskentity.Task{
		ID:          t.ID.String(),
		UserID:      t.UserID.String(),
		Title:       t.Title,
		Description: description,
		Status:      t.Status,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}
