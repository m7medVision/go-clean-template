package query

import (
	"context"
	"fmt"

	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	passkeyrepo "github.com/m7medvision/go-clean-template/internal/repo/passkey"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// GetPasskey reads UserID's passkey ID (base64url): what a transport answers a passkey command with.
// Any other ID, including another user's passkey, is passkeyentity.ErrPasskeyNotFound.
type GetPasskey struct {
	cqrs.Query[passkeyentity.Passkey]

	UserID string
	ID     string
}

type GetPasskeyHandler struct {
	Passkeys passkeyrepo.PasskeyReadModel
}

func (h GetPasskeyHandler) Handle(ctx context.Context, q GetPasskey) (passkeyentity.Passkey, error) {
	var id passkeyentity.PasskeyID
	if err := id.UnmarshalText([]byte(q.ID)); err != nil {
		return passkeyentity.Passkey{}, fmt.Errorf("GetPasskey: %w", err)
	}

	passkey, err := h.Passkeys.Get(ctx, id)
	if err != nil {
		return passkeyentity.Passkey{}, fmt.Errorf("GetPasskey - h.Passkeys.Get: %w", err)
	}

	if err = passkey.ReadableBy(q.UserID); err != nil {
		return passkeyentity.Passkey{}, fmt.Errorf("GetPasskey: %w", err)
	}

	return passkey, nil
}
