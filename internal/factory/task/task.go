// Package task builds the task domain's creating commands with fake values, for seeders and tests.
// It imports its domain's command package for the message types, the entity and pkg/factory, as a
// controller does, and nothing else.
package task

import (
	"slices"

	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/pkg/factory"
)

const (
	_descriptionSentences = 2
	_labels               = 3
	_minEstimate          = 0.5
	_maxEstimate          = 40.0
)

// Task builds a CreateTask command with fake values. A task needs an owner: pass OwnedBy.
func Task(f *factory.Faker) *factory.Factory[command.CreateTask, entity.Written] {
	return factory.New(f, func(f *factory.Faker) command.CreateTask {
		return command.CreateTask{
			Title:       f.Sentence(),
			Description: f.Paragraph(_descriptionSentences),
		}
	})
}

// OwnedBy makes the task belong to userID.
func OwnedBy(userID string) factory.State[command.CreateTask] {
	return func(_ *factory.Faker, t *command.CreateTask) { t.UserID = userID }
}

// Attributes builds a SetTaskAttributes command that gives a task a priority, an estimate and
// labels. It needs a task: pass ForTask.
func Attributes(f *factory.Faker) *factory.Factory[command.SetTaskAttributes, entity.Written] {
	return factory.New(f, func(f *factory.Faker) command.SetTaskAttributes {
		priorities := mongotask.Priorities()

		return command.SetTaskAttributes{
			Patch: mongotask.AttributesPatch{
				Priority: mongotask.SetTo(priorities[f.Number(0, len(priorities)-1)]),
				Estimate: mongotask.SetTo(f.Float64(_minEstimate, _maxEstimate)),
				Labels:   mongotask.SetTo(distinct(f.Words(_labels))),
			},
		}
	})
}

// ForTask makes the attributes apply to taskID, a task userID owns.
func ForTask(userID, taskID string) factory.State[command.SetTaskAttributes] {
	return func(_ *factory.Faker, a *command.SetTaskAttributes) {
		a.UserID, a.TaskID = userID, taskID
	}
}

// distinct sorts words and drops repeats: the domain refuses duplicate labels.
func distinct(words []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(words)))
}
