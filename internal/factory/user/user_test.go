package user_test

import (
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/factory/user"
	"github.com/m7medvision/go-clean-template/internal/repo/memstore"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_accounts = 9
	_seeds    = 20
)

func TestEveryAccountIsValidAndDistinct(t *testing.T) {
	t.Parallel()

	for seed := uint64(1); seed <= _seeds; seed++ {
		f := user.User(factory.NewFaker(seed))
		emails, usernames := map[string]bool{}, map[string]bool{}

		for range _accounts {
			account := f.Make()

			require.NoError(t, userentity.ValidateSignUp(account.Username, account.Email, account.Password), "seed %d", seed)
			assert.False(t, emails[account.Email], "seed %d: %q is the email of two accounts", seed, account.Email)
			assert.False(t, usernames[account.Username], "seed %d: %q is the username of two accounts", seed, account.Username)

			emails[account.Email], usernames[account.Username] = true, true
		}
	}
}

func TestDemoAccountSetsThePublishedCredentials(t *testing.T) {
	t.Parallel()

	account := user.User(factory.NewFaker(1)).Make(user.DemoAccount())

	assert.Equal(t, command.RegisterUser{Username: user.DemoUsername, Email: user.DemoEmail, Password: user.DemoPassword}, account)
	require.NoError(t, userentity.ValidateSignUp(account.Username, account.Email, account.Password))
}

func TestCreateRegistersThroughTheCommandBus(t *testing.T) {
	t.Parallel()

	store := memstore.New(catalog.EventTypes())
	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, command.RegisterUserHandler{Store: store})

	before := time.Now().UTC()
	written, err := user.User(factory.NewFaker(1)).Create(t.Context(), cmds, user.DemoAccount())

	require.NoError(t, err)
	assert.NotEmpty(t, written.ID)

	events := store.Events(userentity.UserStreamID(written.ID))
	require.Len(t, events, 1)

	registered, ok := events[0].(userentity.UserRegistered)
	require.True(t, ok, "the first event is %T", events[0])
	assert.Equal(t, written.ID, registered.UserID)
	assert.Equal(t, user.DemoUsername, registered.Username)
	assert.Equal(t, user.DemoEmail, registered.Email)
	assert.False(t, registered.At.Before(before))

	owner := userentity.User{PasswordHash: registered.PasswordHash}
	assert.True(t, owner.PasswordMatches(user.DemoPassword), "the stored hash is of the demo password")
}
