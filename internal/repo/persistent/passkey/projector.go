package passkey

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// NewProjector keeps webauthn_credentials, the passkey read model, up to date from the passkey
// events. The worker runs it.
func NewProjector(db *antdb.DB) projection.Projector {
	return projection.NewProjector("passkey", []string{"webauthn_credentials"}, passkeyentity.PasskeyEvents(), db, project)
}

// project applies one event to webauthn_credentials. Inserting leaves an existing row alone, so
// replaying a passkey's first event never overwrites it.
func project(ctx context.Context, db *models.AppDB, e *entity.RecordedEvent) error {
	switch ev := e.Event.(type) {
	case passkeyentity.PasskeyRegistered:
		return insertPasskey(ctx, db, ev.PasskeyID, ev.UserID, ev.Name, ev.Credential, ev.At, nil)
	case passkeyentity.PasskeyImported:
		return insertPasskey(ctx, db, ev.PasskeyID, ev.UserID, ev.Name, ev.Credential, ev.CreatedAt, ev.LastUsedAt)
	case passkeyentity.PasskeyRenamed:
		return setPasskeyName(ctx, db, ev.PasskeyID, ev.Name)
	case passkeyentity.PasskeyUsed:
		at := ev.At

		return setPasskeyUsage(ctx, db, ev.PasskeyID, ev.Credential, &at)
	case passkeyentity.PasskeyDeleted:
		return deletePasskey(ctx, db, ev.PasskeyID)
	default:
		return entity.ErrUnhandledEvent
	}
}

func insertPasskey(
	ctx context.Context, db *models.AppDB, id passkeyentity.PasskeyID, userID, name string,
	credential json.RawMessage, created time.Time, lastUsed *time.Time,
) error {
	owner, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("parse user id: %w", err)
	}

	_, err = db.WebauthnCredentials.Upsert(ctx, &models.WebauthnCredential{
		ID: id, UserID: owner, Name: name, Credential: credential, CreatedAt: created, LastUsedAt: lastUsed,
	}, ant.OnConflict(&models.WebauthnCredentials.ID).DoNothing())
	if err != nil {
		return fmt.Errorf("WebauthnCredentials.Upsert: %w", err)
	}

	return nil
}

func setPasskeyName(ctx context.Context, db *models.AppDB, id passkeyentity.PasskeyID, name string) error {
	_, err := db.WebauthnCredentials.Where(ant.Col(&models.WebauthnCredentials.ID).Eq(id)).Update(ctx,
		ant.Set(&models.WebauthnCredentials.Name, name),
	)
	if err != nil {
		return fmt.Errorf("WebauthnCredentials.Update name: %w", err)
	}

	return nil
}

func setPasskeyUsage(ctx context.Context, db *models.AppDB, id passkeyentity.PasskeyID, credential json.RawMessage, at *time.Time) error {
	_, err := db.WebauthnCredentials.Where(ant.Col(&models.WebauthnCredentials.ID).Eq(id)).Update(ctx,
		ant.Set(&models.WebauthnCredentials.Credential, credential),
		ant.Set(&models.WebauthnCredentials.LastUsedAt, at),
	)
	if err != nil {
		return fmt.Errorf("WebauthnCredentials.Update usage: %w", err)
	}

	return nil
}

func deletePasskey(ctx context.Context, db *models.AppDB, id passkeyentity.PasskeyID) error {
	if _, err := db.WebauthnCredentials.Where(ant.Col(&models.WebauthnCredentials.ID).Eq(id)).Delete(ctx); err != nil {
		return fmt.Errorf("WebauthnCredentials.Delete: %w", err)
	}

	return nil
}
