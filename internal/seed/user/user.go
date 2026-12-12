// Package user is the users step of the development dataset.
package user

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	userfactory "github.com/m7medvision/go-clean-template/internal/factory/user"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
)

// _fakedUsers is how many accounts besides the demo one the dataset makes.
const _fakedUsers = 8

// Finder reads a user by email, to skip one a previous run created.
type Finder interface {
	ByEmail(ctx context.Context, email string) (userentity.User, error)
}

// Run makes the demo account and _fakedUsers more, and returns every one it made or found, so the
// tasks step knows whose tasks to make.
func Run(ctx context.Context, buses cqrs.Buses, users Finder, logger *slog.Logger, f *factory.Faker) ([]string, error) {
	accounts := make([]command.RegisterUser, 0, _fakedUsers+1)
	accounts = append(accounts, userfactory.User(f).Make(userfactory.DemoAccount()))

	for range _fakedUsers {
		accounts = append(accounts, userfactory.User(f).Make())
	}

	ids := make([]string, 0, len(accounts))

	for _, a := range accounts {
		id, ok, err := findOrCreate(ctx, buses, users, logger, a)
		if err != nil {
			return nil, err
		}

		if ok {
			ids = append(ids, id)
		}
	}

	logger.InfoContext(ctx, "seed - users", "accounts", len(ids))

	return ids, nil
}

// findOrCreate returns the ID of the user with a's email, creating them when there is none. A
// username another account holds makes the command answer userentity.ErrUserAlreadyExists with no
// user of that email to fall back on: the account is logged and skipped, and ok is false.
func findOrCreate(
	ctx context.Context, buses cqrs.Buses, users Finder, logger *slog.Logger, a command.RegisterUser,
) (id string, ok bool, err error) {
	user, err := users.ByEmail(ctx, a.Email)

	switch {
	case err == nil:
		return user.ID, true, nil
	case !errors.Is(err, userentity.ErrUserNotFound):
		return "", false, fmt.Errorf("seed - findOrCreate - Users.ByEmail: %w", err)
	}

	written, err := cqrs.SendCommand(ctx, buses.Commands, a)

	switch {
	case err == nil:
		return written.ID, true, nil
	case errors.Is(err, userentity.ErrUserAlreadyExists):
		if existing, findErr := users.ByEmail(ctx, a.Email); findErr == nil {
			return existing.ID, true, nil
		}

		logger.WarnContext(ctx, "seed - account skipped: its username is taken", "email", a.Email)

		return "", false, nil
	default:
		return "", false, fmt.Errorf("seed - findOrCreate - RegisterUser: %w", err)
	}
}
