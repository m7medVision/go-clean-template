package query

import (
	"context"
	"fmt"

	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	passkeyrepo "github.com/m7medvision/go-clean-template/internal/repo/passkey"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// ListPasskeys reads UserID's passkeys, oldest first.
type ListPasskeys struct {
	cqrs.Query[[]passkeyentity.Passkey]

	UserID string
}

type ListPasskeysHandler struct {
	Passkeys passkeyrepo.PasskeyReadModel
}

func (h ListPasskeysHandler) Handle(ctx context.Context, q ListPasskeys) ([]passkeyentity.Passkey, error) {
	passkeys, err := h.Passkeys.ListByUser(ctx, q.UserID)
	if err != nil {
		return nil, fmt.Errorf("ListPasskeys - h.Passkeys.ListByUser: %w", err)
	}

	return passkeys, nil
}
