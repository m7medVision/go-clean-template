package seed

import (
	"context"
	"errors"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/entity"
	userfactory "github.com/m7medvision/go-clean-template/internal/factory/user"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// _fakedUsers is how many accounts besides the demo one the dataset makes.
const _fakedUsers = 8

// users makes the demo account and _fakedUsers more, and remembers every one it made or found, so
// the tasks seeder knows whose tasks to make.
func (d *dataset) users(ctx context.Context, env Env) error {
	accounts := make([]command.RegisterUser, 0, _fakedUsers+1)
	accounts = append(accounts, userfactory.User(d.faker).Make(userfactory.DemoAccount()))

	for range _fakedUsers {
		accounts = append(accounts, userfactory.User(d.faker).Make())
	}

	for _, a := range accounts {
		id, ok, err := findOrCreate(ctx, env, a)
		if err != nil {
			return err
		}

		if ok {
			d.userIDs = append(d.userIDs, id)
		}
	}

	env.Logger.InfoContext(ctx, "seed - users", "accounts", len(d.userIDs))

	return nil
}

// findOrCreate returns the ID of the user with a's email, creating them when there is none. A
// username another account holds makes the command answer entity.ErrUserAlreadyExists with no
// user of that email to fall back on: the account is logged and skipped, and ok is false.
func findOrCreate(ctx context.Context, env Env, a command.RegisterUser) (id string, ok bool, err error) {
	user, err := env.Users.ByEmail(ctx, a.Email)

	switch {
	case err == nil:
		return user.ID, true, nil
	case !errors.Is(err, entity.ErrUserNotFound):
		return "", false, fmt.Errorf("seed - findOrCreate - Users.ByEmail: %w", err)
	}

	written, err := cqrs.SendCommand(ctx, env.Buses.Commands, a)

	switch {
	case err == nil:
		return written.ID, true, nil
	case errors.Is(err, entity.ErrUserAlreadyExists):
		if existing, findErr := env.Users.ByEmail(ctx, a.Email); findErr == nil {
			return existing.ID, true, nil
		}

		env.Logger.WarnContext(ctx, "seed - account skipped: its username is taken", "email", a.Email)

		return "", false, nil
	default:
		return "", false, fmt.Errorf("seed - findOrCreate - RegisterUser: %w", err)
	}
}
