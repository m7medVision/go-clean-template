package user

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// NewProjector keeps the user read model, the users and user_identities tables, up to date from the
// user events. The worker runs it.
func NewProjector(db *antdb.DB) projection.Projector {
	return projection.NewProjector("user", []string{"user_identities", "users"}, userentity.UserEvents(), db, project)
}

// project applies one event to the user tables. An existing row is left alone, so replaying a
// user's first event never overwrites it.
func project(ctx context.Context, db *models.AppDB, e *entity.RecordedEvent) error {
	row, identities, err := planUser(e.Event)
	if err != nil {
		return err
	}

	if _, err = db.Users.Upsert(ctx, row, ant.OnConflict(&models.Users.ID).DoNothing()); err != nil {
		return fmt.Errorf("Users.Upsert: %w", err)
	}

	for _, identity := range identities {
		_, err = db.UserIdentities.Upsert(ctx, identity,
			ant.OnConflict(&models.UserIdentities.Issuer).And(ant.F(&models.UserIdentities.Subject)).DoNothing())
		if err != nil {
			return fmt.Errorf("UserIdentities.Upsert: %w", err)
		}
	}

	return nil
}

func planUser(e entity.Event) (*models.User, []*models.UserIdentity, error) {
	switch ev := e.(type) {
	case userentity.UserRegistered:
		row, err := userRow(ev.UserID, ev.Username, ev.Email, ev.PasswordHash, ev.At, ev.At)
		if err != nil {
			return nil, nil, err
		}

		return row, nil, nil
	case userentity.UserRegisteredViaOIDC:
		return planOIDC(&ev)
	case userentity.UserImported:
		return planImport(&ev)
	default:
		return nil, nil, entity.ErrUnhandledEvent
	}
}

func planOIDC(ev *userentity.UserRegisteredViaOIDC) (*models.User, []*models.UserIdentity, error) {
	row, err := userRow(ev.UserID, ev.Username, ev.Email, "", ev.At, ev.At)
	if err != nil {
		return nil, nil, err
	}

	return row, []*models.UserIdentity{identityRow(ev.Issuer, ev.Subject, row.ID, ev.At)}, nil
}

func planImport(ev *userentity.UserImported) (*models.User, []*models.UserIdentity, error) {
	row, err := userRow(ev.UserID, ev.Username, ev.Email, ev.PasswordHash, ev.CreatedAt, ev.UpdatedAt)
	if err != nil {
		return nil, nil, err
	}

	identities := make([]*models.UserIdentity, 0, len(ev.Identities))
	for _, i := range ev.Identities {
		identities = append(identities, identityRow(i.Issuer, i.Subject, row.ID, i.CreatedAt))
	}

	return row, identities, nil
}

func userRow(id, username, email, hash string, created, updated time.Time) (*models.User, error) {
	parsed, err := parseUUID(id, "user id")
	if err != nil {
		return nil, err
	}

	return &models.User{
		ID: parsed, Username: username, Email: email, PasswordHash: hash, CreatedAt: created, UpdatedAt: updated,
	}, nil
}

func identityRow(issuer, subject string, userID uuid.UUID, created time.Time) *models.UserIdentity {
	return &models.UserIdentity{Issuer: issuer, Subject: subject, UserID: userID, CreatedAt: created}
}

func parseUUID(id, what string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("parse %s: %w", what, err)
	}

	return parsed, nil
}
