package seed

import (
	"context"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/entity"
	taskfactory "github.com/m7medvision/go-clean-template/internal/factory/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

const (
	// _tasksPerUser is how many tasks each user of the dataset gets.
	_tasksPerUser = 12
	// _oneTask is the page size that asks whether a user has any task at all.
	_oneTask = 1
	// _statuses is how many statuses a task can have: about a third of the tasks end in each.
	_statuses = 3
	// _coin is the two sides of the coin that decides whether a task gets attributes.
	_coin = 2
)

// tasks gives every user the dataset knows _tasksPerUser tasks, and skips a user who already has
// one, so a second run makes nothing.
func (d *dataset) tasks(ctx context.Context, env Env) error {
	created := 0

	for _, userID := range d.userIDs {
		page, err := cqrs.SendQuery(ctx, env.Buses.Queries,
			query.ListTasks{UserID: userID, Page: entity.Page{Limit: _oneTask}})
		if err != nil {
			return fmt.Errorf("seed - tasks - ListTasks: %w", err)
		}

		if page.Total > 0 {
			continue
		}

		if err := d.tasksFor(ctx, env, userID); err != nil {
			return err
		}

		created += _tasksPerUser
	}

	env.Logger.InfoContext(ctx, "seed - tasks", "users", len(d.userIDs), "created", created)

	return nil
}

// tasksFor creates a user's tasks, moves each into a status and describes about half of them.
func (d *dataset) tasksFor(ctx context.Context, env Env, userID string) error {
	for range _tasksPerUser {
		written, err := taskfactory.Task(d.faker).Create(ctx, env.Buses.Commands, taskfactory.OwnedBy(userID))
		if err != nil {
			return fmt.Errorf("seed - tasksFor - Task.Create: %w", err)
		}

		if err := d.moveAlong(ctx, env, userID, written.ID); err != nil {
			return err
		}

		if err := d.describe(ctx, env, userID, written.ID); err != nil {
			return err
		}
	}

	return nil
}

// moveAlong leaves about a third of the tasks todo, moves about a third to in_progress and the
// rest to done, so a list shows every status. A task reaches done through in_progress: the domain
// allows no other way.
func (d *dataset) moveAlong(ctx context.Context, env Env, userID, taskID string) error {
	var steps []entity.TaskStatus

	switch d.faker.Number(0, _statuses-1) {
	case 0:
		return nil
	case 1:
		steps = []entity.TaskStatus{entity.TaskStatusInProgress}
	default:
		steps = []entity.TaskStatus{entity.TaskStatusInProgress, entity.TaskStatusDone}
	}

	for _, status := range steps {
		if _, err := cqrs.SendCommand(ctx, env.Buses.Commands,
			command.TransitionTask{UserID: userID, TaskID: taskID, Status: status}); err != nil {
			return fmt.Errorf("seed - moveAlong - TransitionTask: %w", err)
		}
	}

	return nil
}

// describe gives about half the tasks attributes.
func (d *dataset) describe(ctx context.Context, env Env, userID, taskID string) error {
	if d.faker.Number(0, _coin-1) == 0 {
		return nil
	}

	_, err := taskfactory.Attributes(d.faker).Create(ctx, env.Buses.Commands, taskfactory.ForTask(userID, taskID))
	if err != nil {
		return fmt.Errorf("seed - describe - Attributes.Create: %w", err)
	}

	return nil
}
