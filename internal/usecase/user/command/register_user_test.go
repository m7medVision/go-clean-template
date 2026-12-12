package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/memstore"
	"github.com/m7medvision/go-clean-template/internal/usecase/behavior"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func now() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }

func TestRegisterUserRecordsUserRegisteredWithAHash(t *testing.T) {
	t.Parallel()

	store := memstore.New(catalog.EventTypes())
	h := command.RegisterUserHandler{Store: store, Now: now}

	written, err := h.Handle(context.Background(),
		command.RegisterUser{Username: "jo", Email: "jo@example.com", Password: "secret-pass"})
	require.NoError(t, err)

	events := store.Events(userentity.UserStreamID(written.ID))
	require.Len(t, events, 1)

	registered, ok := events[0].(userentity.UserRegistered)
	require.True(t, ok)
	assert.Equal(t, written.ID, registered.UserID)
	assert.Equal(t, "jo", registered.Username)
	assert.Equal(t, "jo@example.com", registered.Email)
	assert.Equal(t, now(), registered.At)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(registered.PasswordHash), []byte("secret-pass")))
}

func TestRegisterUserRefusesATakenEmailOrUsername(t *testing.T) {
	t.Parallel()

	store := memstore.New(catalog.EventTypes())
	h := command.RegisterUserHandler{Store: store}

	_, err := h.Handle(context.Background(), command.RegisterUser{Username: "jo", Email: "jo@example.com", Password: "p"})
	require.NoError(t, err)

	_, err = h.Handle(context.Background(), command.RegisterUser{Username: "other", Email: "jo@example.com", Password: "p"})
	require.ErrorIs(t, err, userentity.ErrUserAlreadyExists)

	_, err = h.Handle(context.Background(), command.RegisterUser{Username: "jo", Email: "other@example.com", Password: "p"})
	require.ErrorIs(t, err, userentity.ErrUserAlreadyExists)
}

func TestRegisterUserIsLimitedBySignUpWithNoAccount(t *testing.T) {
	t.Parallel()

	var c behavior.Limited = command.RegisterUser{Username: "jo", Email: "jo@example.com", Password: "secret-pass"}

	assert.Equal(t, "sign-up", c.LimitScope())
	assert.Empty(t, c.LimitAccount())
}
