// Package user implements the user read model on Postgres (the users and user_identities tables),
// the projector that writes it from the user events, and the importer that turns rows written
// before users stored events into events.
package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Repo reads the users table. Its queries join the transaction the context carries.
type Repo struct {
	db *antdb.DB
}

func NewReadModel(db *antdb.DB) repo.UserReadModel {
	return &Repo{db: db}
}

// ByID reads the user with id. An ID other than a UUID as the app writes them, in lower case,
// names no user, so it is entity.ErrUserNotFound, not the error users.id would raise.
func (r *Repo) ByID(ctx context.Context, id string) (entity.User, error) {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id {
		return entity.User{}, entity.ErrUserNotFound
	}

	row, err := r.db.Context(ctx).Users.Find(ctx, parsed)
	if err != nil {
		return entity.User{}, mapGetError(err, "ByID - Users.Find")
	}

	return toEntity(row), nil
}

func (r *Repo) ByEmail(ctx context.Context, email string) (entity.User, error) {
	row, err := r.db.Context(ctx).Users.Where(ant.Eq(&models.Users.Email, email)).First(ctx)
	if err != nil {
		return entity.User{}, mapGetError(err, "ByEmail - Users.First")
	}

	return toEntity(row), nil
}

func toEntity(u *models.User) entity.User {
	return entity.User{
		ID:           u.ID.String(),
		Username:     u.Username,
		Email:        u.Email,
		PasswordHash: u.PasswordHash,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	}
}

func mapGetError(err error, op string) error {
	if errors.Is(err, ant.ErrNotFound) {
		return entity.ErrUserNotFound
	}

	return fmt.Errorf("UserReadModel - %s: %w", op, err)
}
