// Package task builds the task domain's creating commands with fake values, for seeders and tests.
// It imports its domain's command package for the message types, the entity and pkg/factory, as a
// controller does, and nothing else.
package task

import (
	"math"
	"slices"

	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/pkg/factory"
)

const (
	_labels         = 3
	_minEstimate    = 0.5
	_maxEstimate    = 40.0
	_estimatePlaces = 10
)

// Task builds a CreateTask command with fake values. A task needs an owner: pass OwnedBy.
func Task(f *factory.Faker) *factory.Factory[command.CreateTask, entity.Written] {
	return factory.New(f, func(f *factory.Faker) command.CreateTask {
		titles := taskTitles()
		descriptions := taskDescriptions()
		i := f.Number(0, len(titles)-1)

		return command.CreateTask{
			Title:       titles[i],
			Description: descriptions[i],
		}
	})
}

func taskTitles() []string {
	return []string{
		"Write the release notes",
		"Review the open pull request",
		"Fix the failing login test",
		"Add pagination to the task list",
		"Document the seed command",
		"Triage the overnight alerts",
		"Ship the metrics dashboard",
		"Rotate the staging credentials",
		"Draft the on-call handover",
		"Remove the unused feature flag",
		"Measure the task list query",
		"Update the local setup guide",
	}
}

func taskDescriptions() []string {
	return []string{
		"Capture what changed and who needs to know.",
		"Leave comments on anything that is unclear.",
		"Reproduce the failure before changing the code.",
		"Keep the current page size and add next and previous.",
		"Say which services the command needs and what it writes.",
		"Group the alerts and close the ones that already recovered.",
		"Show request rate, error rate, and latency for the API.",
		"Replace the old values and confirm the app still starts.",
		"List open incidents, owners, and the next check-in time.",
		"Delete the flag and the branches that still read it.",
		"Record the query plan before and after the change.",
		"Walk through install, seed, and the first sign-in.",
	}
}

// OwnedBy makes the task belong to userID.
func OwnedBy(userID string) factory.State[command.CreateTask] {
	return func(_ *factory.Faker, t *command.CreateTask) { t.UserID = userID }
}

// Titled sets the title and description.
func Titled(title, description string) factory.State[command.CreateTask] {
	return func(_ *factory.Faker, t *command.CreateTask) {
		t.Title, t.Description = title, description
	}
}

// Titles is the readable titles a seeder assigns in order.
func Titles() []string { return taskTitles() }

// Descriptions is the descriptions that pair with Titles.
func Descriptions() []string { return taskDescriptions() }

// Labels is the readable labels a task factory draws from.
func Labels() []string { return taskLabels() }

// Attributes builds a SetTaskAttributes command that gives a task a priority, an estimate and
// labels. It needs a task: pass ForTask.
func Attributes(f *factory.Faker) *factory.Factory[command.SetTaskAttributes, entity.Written] {
	return factory.New(f, func(f *factory.Faker) command.SetTaskAttributes {
		priorities := mongotask.Priorities()

		return command.SetTaskAttributes{
			Patch: mongotask.AttributesPatch{
				Priority: mongotask.SetTo(priorities[f.Number(0, len(priorities)-1)]),
				Estimate: mongotask.SetTo(roundEstimate(f.Float64(_minEstimate, _maxEstimate))),
				Labels:   mongotask.SetTo(pickLabels(f)),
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

func taskLabels() []string {
	return []string{"docs", "backend", "frontend", "bug", "ops", "release"}
}

func pickLabels(f *factory.Faker) []string {
	catalog := taskLabels()
	n := f.Number(1, _labels)
	start := f.Number(0, len(catalog)-1)
	picked := make([]string, 0, n)

	for i := range n {
		picked = append(picked, catalog[(start+i)%len(catalog)])
	}

	return distinct(picked)
}

func roundEstimate(v float64) float64 {
	return math.Round(v*_estimatePlaces) / _estimatePlaces
}

// distinct sorts words and drops repeats: the domain refuses duplicate labels.
func distinct(words []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(words)))
}
