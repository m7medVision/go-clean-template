// Package api holds the OIDC REST request and response types and the handler the command and query
// routes share.
package api

import (
	"log/slog"

	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler is the OIDC routes' buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

// OIDCCallback is what the provider sent back to the web client's callback route.
type OIDCCallback struct {
	Code  string `json:"code"  minLength:"1" doc:"The code query parameter of the callback"`
	State string `json:"state" minLength:"1" doc:"The state query parameter of the callback"`
}

type OIDCStatus struct {
	Enabled bool `json:"enabled" doc:"Whether SSO sign-in is configured"`
}

// OIDCRedirect is where to send the browser to sign in at the provider, and the ceremony state to
// send back to finish.
type OIDCRedirect struct {
	URL           string `json:"url"            doc:"The provider's authorize URL"`
	CeremonyToken string `json:"ceremony_token" doc:"Send it back to finish in the X-Ceremony-Token header"`
}
