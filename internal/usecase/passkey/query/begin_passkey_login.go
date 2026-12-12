package query

import (
	"context"
	"fmt"

	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	passkeyrepo "github.com/m7medvision/go-clean-template/internal/repo/passkey"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// BeginPasskeyLogin returns the request options for a discoverable navigator.credentials.get and the
// token FinishPasskeyLogin needs.
type BeginPasskeyLogin struct {
	cqrs.Query[passkeyentity.CeremonyStarted]
}

type BeginPasskeyLoginHandler struct {
	Ceremony passkeyrepo.PasskeyCeremony
}

func (h BeginPasskeyLoginHandler) Handle(context.Context, BeginPasskeyLogin) (passkeyentity.CeremonyStarted, error) {
	started, err := h.Ceremony.BeginLogin()
	if err != nil {
		return passkeyentity.CeremonyStarted{}, fmt.Errorf("BeginPasskeyLogin: %w", err)
	}

	return started, nil
}
