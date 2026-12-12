package query

import (
	"context"
	"fmt"

	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	userrepo "github.com/m7medvision/go-clean-template/internal/repo/user"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// GetUser reads a user: userentity.ErrUserNotFound when there is none.
type GetUser struct {
	cqrs.Query[userentity.User]

	UserID string
}

type GetUserHandler struct {
	Users userrepo.UserReadModel
}

func (h GetUserHandler) Handle(ctx context.Context, q GetUser) (userentity.User, error) {
	user, err := h.Users.ByID(ctx, q.UserID)
	if err != nil {
		return userentity.User{}, fmt.Errorf("GetUser - h.Users.ByID: %w", err)
	}

	return user, nil
}
