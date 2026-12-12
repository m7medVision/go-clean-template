// Package query holds the user domain's queries, one file each, with their handlers. They read
// only the user read model.
package query

import (
	"context"
	"errors"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/entity"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo"
	userrepo "github.com/m7medvision/go-clean-template/internal/repo/user"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// LogIn checks a password and returns an auth token with the local roles. Every wrong credential
// is userentity.ErrInvalidCredentials alike, so a caller cannot tell which emails exist; a read that
// fails is not a wrong credential, and is returned wrapped. It changes nothing, so it is a query.
type LogIn struct {
	cqrs.Query[entity.SignedIn]

	Email    string
	Password string
}

func (LogIn) LimitScope() string { return entity.LimitSignIn }

func (q LogIn) LimitAccount() string { return q.Email }

type LogInHandler struct {
	Users    userrepo.UserReadModel
	Sessions repo.SessionIssuer
}

func (h LogInHandler) Handle(ctx context.Context, q LogIn) (entity.SignedIn, error) {
	user, err := h.Users.ByEmail(ctx, q.Email)
	if errors.Is(err, userentity.ErrUserNotFound) {
		return entity.SignedIn{}, userentity.ErrInvalidCredentials
	}

	if err != nil {
		return entity.SignedIn{}, fmt.Errorf("LogIn - h.Users.ByEmail: %w", err)
	}

	if !user.PasswordMatches(q.Password) {
		return entity.SignedIn{}, userentity.ErrInvalidCredentials
	}

	token, err := h.Sessions.Issue(user.ID, entity.LocalRoles())
	if err != nil {
		return entity.SignedIn{}, fmt.Errorf("LogIn - h.Sessions.Issue: %w", err)
	}

	return entity.SignedIn{ID: user.ID, Token: token}, nil
}
