package analytics

import (
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
)

type TaskCreated struct{}

type TaskStatusChanged struct {
	From taskentity.TaskStatus `json:"from"`
	To   taskentity.TaskStatus `json:"to"`
}

func (TaskCreated) Name() string { return "task_created" }

func (TaskStatusChanged) Name() string { return "task_status_changed" }

func taskEvents() []Properties {
	return []Properties{TaskCreated{}, TaskStatusChanged{}}
}
