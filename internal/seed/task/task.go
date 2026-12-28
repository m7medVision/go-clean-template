// Package task is the tasks step of the development dataset.
package task

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	taskfactory "github.com/m7medvision/go-clean-template/internal/factory/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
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

// Run gives every user _tasksPerUser tasks, and skips a user who already has one, so a second run
// makes nothing.
func Run(ctx context.Context, buses cqrs.Buses, logger *slog.Logger, f *factory.Faker, userIDs []string) error {
	created := 0

	for _, userID := range userIDs {
		page, err := cqrs.SendQuery(ctx, buses.Queries,
			query.ListTasks{UserID: userID, Page: entity.Page{Limit: _oneTask}})
		if err != nil {
			return fmt.Errorf("seed - tasks - ListTasks: %w", err)
		}

		if page.Total > 0 {
			continue
		}

		if err := tasksFor(ctx, buses, f, userID); err != nil {
			return err
		}

		created += _tasksPerUser
	}

	logger.InfoContext(ctx, "seed - tasks", "users", len(userIDs), "created", created)

	return nil
}

// tasksFor creates a user's tasks, moves each into a status and describes about half of them.
func tasksFor(ctx context.Context, buses cqrs.Buses, f *factory.Faker, userID string) error {
	titles := taskfactory.Titles()
	descriptions := taskfactory.Descriptions()

	for i := range _tasksPerUser {
		written, err := taskfactory.Task(f).Create(ctx, buses.Commands,
			taskfactory.OwnedBy(userID),
			taskfactory.Titled(titles[i%len(titles)], descriptions[i%len(descriptions)]))
		if err != nil {
			return fmt.Errorf("seed - tasksFor - Task.Create: %w", err)
		}

		if err := moveAlong(ctx, buses, f, userID, written.ID); err != nil {
			return err
		}

		if err := describe(ctx, buses, f, userID, written.ID); err != nil {
			return err
		}
	}

	return nil
}

// moveAlong leaves about a third of the tasks todo, moves about a third to in_progress and the
// rest to done, so a list shows every status. A task reaches done through in_progress: the domain
// allows no other way.
func moveAlong(ctx context.Context, buses cqrs.Buses, f *factory.Faker, userID, taskID string) error {
	var steps []taskentity.TaskStatus

	switch f.Number(0, _statuses-1) {
	case 0:
		return nil
	case 1:
		steps = []taskentity.TaskStatus{taskentity.TaskStatusInProgress}
	default:
		steps = []taskentity.TaskStatus{taskentity.TaskStatusInProgress, taskentity.TaskStatusDone}
	}

	for _, status := range steps {
		if _, err := cqrs.SendCommand(ctx, buses.Commands,
			command.TransitionTask{UserID: userID, TaskID: taskID, Status: status}); err != nil {
			return fmt.Errorf("seed - moveAlong - TransitionTask: %w", err)
		}
	}

	return nil
}

// describe gives about half the tasks attributes.
func describe(ctx context.Context, buses cqrs.Buses, f *factory.Faker, userID, taskID string) error {
	if f.Number(0, _coin-1) == 0 {
		return nil
	}

	_, err := taskfactory.Attributes(f).Create(ctx, buses.Commands, taskfactory.ForTask(userID, taskID))
	if err != nil {
		return fmt.Errorf("seed - describe - Attributes.Create: %w", err)
	}

	return nil
}
