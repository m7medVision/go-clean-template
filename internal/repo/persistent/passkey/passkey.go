// Package passkey implements the passkey read model on Postgres (webauthn_credentials), the
// used-challenge guard, the projector that writes the read model from the passkey events, and the
// importer that turns rows stored before passkeys stored events into events.
package passkey

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	passkeyrepo "github.com/m7medvision/go-clean-template/internal/repo/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Repo reads webauthn_credentials. Its queries join the transaction the context carries.
type Repo struct {
	db *antdb.DB
}

func NewReadModel(db *antdb.DB) passkeyrepo.PasskeyReadModel {
	return &Repo{db: db}
}

func (r *Repo) Get(ctx context.Context, id passkeyentity.PasskeyID) (passkeyentity.Passkey, error) {
	row, err := r.db.Context(ctx).WebauthnCredentials.
		Where(ant.Col(&models.WebauthnCredentials.ID).Eq(id)).
		First(ctx)
	if err != nil {
		if errors.Is(err, ant.ErrNotFound) {
			return passkeyentity.Passkey{}, passkeyentity.ErrPasskeyNotFound
		}

		return passkeyentity.Passkey{}, fmt.Errorf("PasskeyReadModel - Get - WebauthnCredentials.First: %w", err)
	}

	return toEntity(row), nil
}

// ListByUser returns the user's passkeys, oldest first.
func (r *Repo) ListByUser(ctx context.Context, userID string) ([]passkeyentity.Passkey, error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("PasskeyReadModel - ListByUser - uuid.Parse: %w", err)
	}

	rows, err := r.db.Context(ctx).WebauthnCredentials.
		Where(ant.Eq(&models.WebauthnCredentials.UserID, id)).
		OrderBy(&models.WebauthnCredentials.CreatedAt).
		ThenBy(&models.WebauthnCredentials.ID).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("PasskeyReadModel - ListByUser - WebauthnCredentials.All: %w", err)
	}

	passkeys := make([]passkeyentity.Passkey, len(rows))
	for i := range rows {
		passkeys[i] = toEntity(rows[i])
	}

	return passkeys, nil
}

func toEntity(p *models.WebauthnCredential) passkeyentity.Passkey {
	return passkeyentity.Passkey{
		ID:         p.ID,
		UserID:     p.UserID.String(),
		Name:       p.Name,
		Credential: p.Credential,
		CreatedAt:  p.CreatedAt,
		LastUsedAt: p.LastUsedAt,
	}
}

// Guard keeps the used login challenges in webauthn_used_challenges.
type Guard struct {
	db *antdb.DB
}

func NewGuard(db *antdb.DB) passkeyrepo.ChallengeGuard {
	return &Guard{db: db}
}

// Burn forgets the challenges whose ceremonies have expired (a token that old is rejected before
// its challenge is ever looked up), records hash as used until expiresAt, and runs then, in one
// transaction. The insert is the check: a hash already present inserts no row, so two concurrent
// finishes of one ceremony cannot both succeed.
func (g *Guard) Burn(ctx context.Context, hash []byte, expiresAt time.Time, then func(ctx context.Context) error) error {
	return g.db.InTx(ctx, func(ctx context.Context) error {
		db := g.db.Context(ctx)

		_, err := db.WebauthnUsedChallenges.
			Where(ant.Past(&models.WebauthnUsedChallenges.ExpiresAt)).
			Delete(ctx)
		if err != nil {
			return fmt.Errorf("ChallengeGuard - Burn - WebauthnUsedChallenges.Delete: %w", err)
		}

		wrote, err := db.WebauthnUsedChallenges.Upsert(ctx,
			&models.WebauthnUsedChallenge{ChallengeHash: hash, ExpiresAt: expiresAt},
			ant.OnConflict(&models.WebauthnUsedChallenges.ChallengeHash).DoNothing())
		if err != nil {
			return fmt.Errorf("ChallengeGuard - Burn - WebauthnUsedChallenges.Upsert: %w", err)
		}

		if !wrote {
			return passkeyentity.ErrPasskeyChallengeUsed
		}

		return then(ctx)
	})
}
