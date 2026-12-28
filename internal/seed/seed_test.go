package seed_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/memstore"
	"github.com/m7medvision/go-clean-template/internal/repo/repomock"
	"github.com/m7medvision/go-clean-template/internal/seed"
	taskcommand "github.com/m7medvision/go-clean-template/internal/usecase/task/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/task/query"
	usercommand "github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/m7medvision/go-clean-template/pkg/flags/flagstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const (
	_accounts     = 9
	_tasksPerUser = 12
	_share        = 4
)

var errSeeder = errors.New("seeder failed")

// fixture is the app's write side without a database: the command handlers over the in-memory
// event store, the query handlers over mocks of the read models, and a step that keeps the doubles
// in step with what the bus wrote, as the projectors do for the app.
type fixture struct {
	env    seed.Env
	users  *userFinder
	tasks  *taskFinder
	attrs  *attributes
	writes int
}

func newFixture(t *testing.T, steps ...cqrs.Step) *fixture {
	t.Helper()

	f := &fixture{
		users: &userFinder{byEmail: map[string]userentity.User{}},
		tasks: &taskFinder{byID: map[string]taskentity.Task{}},
		attrs: &attributes{byTask: map[string]mongotask.Attributes{}},
	}

	ctrl := gomock.NewController(t)
	store := memstore.New(catalog.EventTypes())
	flags := flagstest.New(t, nil)

	tasks := repomock.NewMockTaskReadModel(ctrl)
	tasks.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(f.tasks.get).AnyTimes()
	tasks.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(f.tasks.list).AnyTimes()

	attrs := repomock.NewMockTaskAttributesStore(ctrl)
	attrs.EXPECT().Patch(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(f.attrs.patch).AnyTimes()
	attrs.EXPECT().GetMany(gomock.Any(), gomock.Any()).DoAndReturn(f.attrs.getMany).AnyTimes()

	cmds := cqrs.NewCommands(append([]cqrs.Step{f.record}, steps...)...)
	cqrs.HandleCommand(cmds, usercommand.RegisterUserHandler{Store: store})
	cqrs.HandleCommand(cmds, taskcommand.CreateTaskHandler{Store: store})
	cqrs.HandleCommand(cmds, taskcommand.TransitionTaskHandler{Store: store})
	cqrs.HandleCommand(cmds, taskcommand.SetTaskAttributesHandler{Tasks: tasks, Attributes: attrs, Flags: flags})

	qs := cqrs.NewQueries()
	cqrs.HandleQuery(qs, query.ListTasksHandler{Tasks: tasks, Attributes: attrs, Flags: flags})

	f.env = seed.Env{
		Buses: cqrs.Buses{Commands: cmds, Queries: qs}, Users: f.users, Logger: slog.New(slog.DiscardHandler),
	}

	return f
}

// record is the step that plays the projectors: it notes every user and task the bus wrote, and
// counts the commands that appended events.
func (f *fixture) record(ctx context.Context, msg cqrs.Message, next cqrs.Next) (any, error) {
	out, err := next(ctx)
	if err != nil {
		return out, err
	}

	written, ok := out.(entity.Written)
	if !ok {
		return out, nil
	}

	switch cmd := msg.Body.(type) {
	case usercommand.RegisterUser:
		f.users.add(&userentity.User{ID: written.ID, Username: cmd.Username, Email: cmd.Email})
	case taskcommand.CreateTask:
		f.tasks.add(&taskentity.Task{
			ID: written.ID, UserID: cmd.UserID, Title: cmd.Title, Description: cmd.Description,
			Status: taskentity.TaskStatusTodo,
		})
	case taskcommand.TransitionTask:
		f.tasks.move(cmd.TaskID, cmd.Status)
	}

	if len(written.Events) > 0 {
		f.writes++
	}

	return out, nil
}

// userFinder answers ByEmail from the users the bus created, as the user projector does.
type userFinder struct {
	mu      sync.Mutex
	byEmail map[string]userentity.User
}

func (u *userFinder) ByEmail(_ context.Context, email string) (userentity.User, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	user, ok := u.byEmail[email]
	if !ok {
		return userentity.User{}, userentity.ErrUserNotFound
	}

	return user, nil
}

func (u *userFinder) add(user *userentity.User) {
	u.mu.Lock()
	defer u.mu.Unlock()

	u.byEmail[user.Email] = *user
}

func (u *userFinder) count() int {
	u.mu.Lock()
	defer u.mu.Unlock()

	return len(u.byEmail)
}

// taskFinder answers the task read model from the tasks the bus created and moved.
type taskFinder struct {
	mu   sync.Mutex
	byID map[string]taskentity.Task
}

func (t *taskFinder) get(_ context.Context, taskID string) (taskentity.Task, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	task, ok := t.byID[taskID]
	if !ok {
		return taskentity.Task{}, taskentity.ErrTaskNotFound
	}

	return task, nil
}

func (t *taskFinder) list(_ context.Context, userID string, status *taskentity.TaskStatus, _ string, _ entity.Page) (entity.List[taskentity.Task], error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	var items []taskentity.Task

	for id := range t.byID {
		if task := t.byID[id]; task.UserID == userID && (status == nil || task.Status == *status) {
			items = append(items, task)
		}
	}

	return entity.List[taskentity.Task]{Items: items, Total: len(items)}, nil
}

func (t *taskFinder) add(task *taskentity.Task) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.byID[task.ID] = *task
}

func (t *taskFinder) move(taskID string, status taskentity.TaskStatus) {
	t.mu.Lock()
	defer t.mu.Unlock()

	task := t.byID[taskID]
	task.Status = status
	t.byID[taskID] = task
}

func (t *taskFinder) all() []taskentity.Task {
	t.mu.Lock()
	defer t.mu.Unlock()

	all := make([]taskentity.Task, 0, len(t.byID))
	for id := range t.byID {
		all = append(all, t.byID[id])
	}

	return all
}

func (t *taskFinder) of(userID string) []taskentity.Task {
	all := t.all()

	var own []taskentity.Task

	for i := range all {
		if all[i].UserID == userID {
			own = append(own, all[i])
		}
	}

	return own
}

// attributes keeps one document per task, as the MongoDB store does.
type attributes struct {
	mu      sync.Mutex
	byTask  map[string]mongotask.Attributes
	patches int
}

func (a *attributes) patch(_ context.Context, taskID string, p mongotask.AttributesPatch) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	attrs := a.byTask[taskID]

	if p.Priority.Set {
		attrs.Priority = p.Priority.Value
	}

	if p.Estimate.Set {
		attrs.Estimate = p.Estimate.Value
	}

	if p.Labels.Set && p.Labels.Value != nil {
		attrs.Labels = *p.Labels.Value
	}

	a.byTask[taskID] = attrs
	a.patches++

	return nil
}

func (a *attributes) getMany(_ context.Context, taskIDs []string) (map[string]mongotask.Attributes, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	many := map[string]mongotask.Attributes{}

	for _, id := range taskIDs {
		if attrs, ok := a.byTask[id]; ok {
			many[id] = attrs
		}
	}

	return many, nil
}

func (a *attributes) all() map[string]mongotask.Attributes {
	a.mu.Lock()
	defer a.mu.Unlock()

	all := make(map[string]mongotask.Attributes, len(a.byTask))
	for id, attrs := range a.byTask {
		all[id] = attrs
	}

	return all
}

func TestASecondRunMakesNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	writes, patches := f.writes, f.attrs.patches
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	assert.Positive(t, writes, "the first run wrote nothing")
	assert.Equal(t, writes, f.writes, "the second run sent a command that wrote")
	assert.Equal(t, patches, f.attrs.patches, "the second run patched attributes")
}

func TestAFailingSeederStopsTheRunWithItsName(t *testing.T) {
	t.Parallel()

	var ran []string

	seeders := []seed.Seeder{
		{Name: "first", Run: func(context.Context, seed.Env) error {
			ran = append(ran, "first")

			return nil
		}},
		{Name: "second", Run: func(context.Context, seed.Env) error {
			ran = append(ran, "second")

			return errSeeder
		}},
		{Name: "third", Run: func(context.Context, seed.Env) error {
			ran = append(ran, "third")

			return nil
		}},
	}

	err := seed.Run(t.Context(), seed.Env{}, seeders)

	require.ErrorIs(t, err, errSeeder)
	assert.Contains(t, err.Error(), "second")
	assert.Equal(t, []string{"first", "second"}, ran)
}
