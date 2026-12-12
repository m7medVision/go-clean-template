package task

import (
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
)

// TaskCreated is a task's first event.
type TaskCreated struct {
	TaskID      string    `json:"task_id"`
	UserID      string    `json:"user_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	At          time.Time `json:"at"`
}

// TaskUpdated replaces a task's title and description.
type TaskUpdated struct {
	TaskID      string    `json:"task_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	At          time.Time `json:"at"`
}

// TaskTransitioned moves a task from one status to the next.
type TaskTransitioned struct {
	TaskID string     `json:"task_id"`
	From   TaskStatus `json:"from"`
	To     TaskStatus `json:"to"`
	At     time.Time  `json:"at"`
}

// TaskDeleted ends a task: its stream stays, and loads as not found.
type TaskDeleted struct {
	TaskID string    `json:"task_id"`
	At     time.Time `json:"at"`
}

// TaskImported is a task written before tasks stored events: the backfill's one event per row,
// carrying the row whole.
type TaskImported struct {
	TaskID      string     `json:"task_id"`
	UserID      string     `json:"user_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      TaskStatus `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (TaskCreated) EventType() string { return "TaskCreated" }

// SchemaVersion is the version of the event's shape, raised with an upcast when it changes.
func (TaskCreated) SchemaVersion() int { return 1 }

func (TaskUpdated) EventType() string { return "TaskUpdated" }

func (TaskUpdated) SchemaVersion() int { return 1 }

func (TaskTransitioned) EventType() string { return "TaskTransitioned" }

func (TaskTransitioned) SchemaVersion() int { return 1 }

func (TaskDeleted) EventType() string { return "TaskDeleted" }

func (TaskDeleted) SchemaVersion() int { return 1 }

func (TaskImported) EventType() string { return "TaskImported" }

func (TaskImported) SchemaVersion() int { return 1 }

// TaskEvents lists the task events, one zero value each.
func TaskEvents() []entity.Event {
	return []entity.Event{TaskCreated{}, TaskUpdated{}, TaskTransitioned{}, TaskDeleted{}, TaskImported{}}
}
