package task

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// NewProjector keeps the tasks table, the task read model, up to date from the task events. The
// worker runs it.
func NewProjector(db *antdb.DB) projection.Projector {
	return projection.NewProjector("task", []string{"tasks"}, taskentity.TaskEvents(), db, project)
}

// project applies one event to the tasks table. Inserting leaves an existing row alone, so
// replaying a task's first event never overwrites it.
func project(ctx context.Context, db *models.AppDB, e *entity.RecordedEvent) error {
	switch ev := e.Event.(type) {
	case taskentity.TaskCreated:
		return insertTask(ctx, db, ev.TaskID, ev.UserID, ev.Title, ev.Description, taskentity.TaskStatusTodo, ev.At, ev.At)
	case taskentity.TaskImported:
		return insertTask(ctx, db, ev.TaskID, ev.UserID, ev.Title, ev.Description, ev.Status, ev.CreatedAt, ev.UpdatedAt)
	case taskentity.TaskUpdated:
		return setTaskText(ctx, db, ev.TaskID, ev.Title, ev.Description, ev.At)
	case taskentity.TaskTransitioned:
		return setTaskStatus(ctx, db, ev.TaskID, ev.To, ev.At)
	case taskentity.TaskDeleted:
		return deleteTask(ctx, db, ev.TaskID)
	default:
		return entity.ErrUnhandledEvent
	}
}

func insertTask(
	ctx context.Context, db *models.AppDB, taskID, userID, title, description string,
	status taskentity.TaskStatus, created, updated time.Time,
) error {
	id, err := parseUUID(taskID, "task id")
	if err != nil {
		return err
	}

	owner, err := parseUUID(userID, "user id")
	if err != nil {
		return err
	}

	_, err = db.Tasks.Upsert(ctx, &models.Task{
		ID: id, UserID: owner, Title: title, Description: &description, Status: status,
		CreatedAt: created, UpdatedAt: updated,
	}, ant.OnConflict(&models.Tasks.ID).DoNothing())
	if err != nil {
		return fmt.Errorf("Tasks.Upsert: %w", err)
	}

	return nil
}

func setTaskText(ctx context.Context, db *models.AppDB, taskID, title, description string, at time.Time) error {
	id, err := parseUUID(taskID, "task id")
	if err != nil {
		return err
	}

	_, err = db.Tasks.Where(ant.Eq(&models.Tasks.ID, id)).Update(ctx,
		ant.Set(&models.Tasks.Title, title),
		ant.Set(&models.Tasks.Description, &description),
		ant.Set(&models.Tasks.UpdatedAt, at),
	)
	if err != nil {
		return fmt.Errorf("Tasks.Update text: %w", err)
	}

	return nil
}

func setTaskStatus(ctx context.Context, db *models.AppDB, taskID string, status taskentity.TaskStatus, at time.Time) error {
	id, err := parseUUID(taskID, "task id")
	if err != nil {
		return err
	}

	_, err = db.Tasks.Where(ant.Eq(&models.Tasks.ID, id)).Update(ctx,
		ant.Set(&models.Tasks.Status, status),
		ant.Set(&models.Tasks.UpdatedAt, at),
	)
	if err != nil {
		return fmt.Errorf("Tasks.Update status: %w", err)
	}

	return nil
}

func deleteTask(ctx context.Context, db *models.AppDB, taskID string) error {
	id, err := parseUUID(taskID, "task id")
	if err != nil {
		return err
	}

	if _, err = db.Tasks.Where(ant.Eq(&models.Tasks.ID, id)).Delete(ctx); err != nil {
		return fmt.Errorf("Tasks.Delete: %w", err)
	}

	return nil
}

func parseUUID(id, what string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("parse %s: %w", what, err)
	}

	return parsed, nil
}
