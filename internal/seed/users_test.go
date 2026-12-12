package seed_test

import (
	"context"
	"testing"

	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	userfactory "github.com/m7medvision/go-clean-template/internal/factory/user"
	"github.com/m7medvision/go-clean-template/internal/seed"
	usercommand "github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheFirstRunMakesTheDemoAccountAndEightMore(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	assert.Equal(t, _accounts, f.users.count())

	demo, err := f.users.ByEmail(t.Context(), userfactory.DemoEmail)
	require.NoError(t, err)
	assert.NotEmpty(t, demo.ID)
	assert.Equal(t, userfactory.DemoUsername, demo.Username)
}

func TestAnAccountThatExistsIsReused(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.users.add(&userentity.User{ID: "existing-user", Username: userfactory.DemoUsername, Email: userfactory.DemoEmail})

	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	assert.Equal(t, _accounts, f.users.count(), "the demo account was created again")
	assert.Len(t, f.tasks.of("existing-user"), _tasksPerUser, "the account that exists got no tasks")
}

func TestAnAccountWhoseUsernameIsTakenIsSkipped(t *testing.T) {
	t.Parallel()

	users := userfactory.User(factory.NewFaker(1))
	users.Make(userfactory.DemoAccount())
	users.Make()

	taken := users.Make().Email

	f := newFixture(t, refuse(taken))
	require.NoError(t, seed.Run(t.Context(), f.env, seed.All(factory.NewFaker(1))))

	assert.Equal(t, _accounts-1, f.users.count())

	_, err := f.users.ByEmail(t.Context(), taken)
	assert.ErrorIs(t, err, userentity.ErrUserNotFound)
}

// refuse answers userentity.ErrUserAlreadyExists to the registration of email, as a username another
// account holds does.
func refuse(email string) cqrs.Step {
	return func(ctx context.Context, msg cqrs.Message, next cqrs.Next) (any, error) {
		if cmd, ok := msg.Body.(usercommand.RegisterUser); ok && cmd.Email == email {
			return nil, userentity.ErrUserAlreadyExists
		}

		return next(ctx)
	}
}
