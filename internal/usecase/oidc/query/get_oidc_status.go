package query

import (
	"context"

	oidcrepo "github.com/m7medvision/go-clean-template/internal/repo/oidc"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// GetOIDCStatus reads whether SSO is configured, for the sign-in page to offer it.
type GetOIDCStatus struct {
	cqrs.Query[bool]
}

type GetOIDCStatusHandler struct {
	SSO oidcrepo.SSOProvider
}

func (h GetOIDCStatusHandler) Handle(context.Context, GetOIDCStatus) (bool, error) {
	return h.SSO.Enabled(), nil
}
