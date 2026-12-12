// Package task implements the task read model on Postgres (the tasks table), the projector that
// writes it from the task events, and the importer that turns rows written before tasks stored
// events into events.
package task

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Repo reads the tasks table. Its queries join the transaction the context carries.
type Repo struct {
	db *antdb.DB
}

func NewReadModel(db *antdb.DB) repo.TaskReadModel {
	return &Repo{db: db}
}

// Get reads the task with taskID. An ID other than a UUID as the app writes them, in lower case,
// names no task, so it is entity.ErrTaskNotFound, as it is on the write side, not the error
// tasks.id would raise.
func (r *Repo) Get(ctx context.Context, taskID string) (entity.Task, error) {
	id, err := uuid.Parse(taskID)
	if err != nil || id.String() != taskID {
		return entity.Task{}, entity.ErrTaskNotFound
	}

	row, err := r.db.Context(ctx).Tasks.Find(ctx, id)
	if err != nil {
		if errors.Is(err, ant.ErrNotFound) {
			return entity.Task{}, entity.ErrTaskNotFound
		}

		return entity.Task{}, fmt.Errorf("TaskReadModel - Get - Tasks.Find: %w", err)
	}

	return toEntity(row), nil
}

func (r *Repo) List(
	ctx context.Context, userID string, status *entity.TaskStatus, page entity.Page,
) (entity.List[entity.Task], error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return entity.List[entity.Task]{}, fmt.Errorf("TaskReadModel - List - uuid.Parse: %w", err)
	}

	q := r.db.Context(ctx).Tasks.Where(ant.Eq(&models.Tasks.UserID, id))

	return r.page(ctx, q, status, page, "List")
}

func (r *Repo) ListAll(ctx context.Context, status *entity.TaskStatus, page entity.Page) (entity.List[entity.Task], error) {
	q := r.db.Context(ctx).Tasks.Query()

	return r.page(ctx, q, status, page, "ListAll")
}

// page counts the tasks q reads, then reads one page of them, newest first.
func (r *Repo) page(
	ctx context.Context, q *ant.Query[models.Task], status *entity.TaskStatus, page entity.Page, op string,
) (entity.List[entity.Task], error) {
	if status != nil {
		q = q.Where(ant.Eq(&models.Tasks.Status, *status))
	}

	total, err := q.Count(ctx)
	if err != nil {
		return entity.List[entity.Task]{}, fmt.Errorf("TaskReadModel - %s - Count: %w", op, err)
	}

	rows, err := q.
		OrderByDesc(&models.Tasks.CreatedAt).
		ThenByDesc(&models.Tasks.ID).
		Limit(page.Size()).
		Offset(page.Offset).
		All(ctx)
	if err != nil {
		return entity.List[entity.Task]{}, fmt.Errorf("TaskReadModel - %s - All: %w", op, err)
	}

	return entity.List[entity.Task]{Items: tasks(rows), Total: int(total)}, nil
}

func tasks(rows []*models.Task) []entity.Task {
	tasks := make([]entity.Task, len(rows))
	for i := range rows {
		tasks[i] = toEntity(rows[i])
	}

	return tasks
}

func toEntity(t *models.Task) entity.Task {
	description := ""
	if t.Description != nil {
		description = *t.Description
	}

	return entity.Task{
		ID:          t.ID.String(),
		UserID:      t.UserID.String(),
		Title:       t.Title,
		Description: description,
		Status:      t.Status,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}
