// Package api holds the passkey REST request and response types and the handler the command and
// query routes share.
package api

import (
	"encoding/json"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Tag is the OpenAPI tag of the passkey management operations.
const Tag = "passkeys"

// Handler is the passkey routes' buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

// PasskeyCredential is the browser's PublicKeyCredential.toJSON() as sent, unparsed. Its shape is
// owned by the WebAuthn spec and checked by the use case, so the schema only requires an object.
type PasskeyCredential json.RawMessage

func (c *PasskeyCredential) UnmarshalJSON(data []byte) error {
	*c = append((*c)[:0], data...)

	return nil
}

func (PasskeyCredential) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type: huma.TypeObject,
		Description: "The browser's PublicKeyCredential.toJSON() from navigator.credentials.create " +
			"(or navigator.credentials.get on sign-in).",
		AdditionalProperties: true,
	}
}

// RenamePasskey's name is trimmed by the use case; one that is blank after trimming gets the default
// name.
type RenamePasskey struct {
	_ struct{} `additionalProperties:"true"`

	Name string `json:"name" minLength:"1" maxLength:"64" example:"Work laptop"`
}

// PasskeyCeremony starts a WebAuthn ceremony: the options to pass to the browser, and the token to
// send back with its answer.
type PasskeyCeremony struct {
	Options       PasskeyOptions `json:"options"`
	CeremonyToken string         `json:"ceremony_token" example:"eyJhbGciOiJIUzI1NiIs..."`
}

// PasskeyOptions is the WebAuthn options JSON (the publicKey member) as the use case wrote it.
type PasskeyOptions json.RawMessage

func (o PasskeyOptions) MarshalJSON() ([]byte, error) {
	if len(o) == 0 {
		return []byte("null"), nil
	}

	return o, nil
}

func (PasskeyOptions) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type: huma.TypeObject,
		Description: "WebAuthn options JSON for PublicKeyCredential.parseCreationOptionsFromJSON " +
			"(or parseRequestOptionsFromJSON on sign-in).",
		AdditionalProperties: true,
	}
}

type PasskeyList struct {
	Passkeys []passkeyentity.Passkey `json:"passkeys" nullable:"false"`
}

// NewPasskeyList answers an empty list as [], not null.
func NewPasskeyList(passkeys []passkeyentity.Passkey) PasskeyList {
	if passkeys == nil {
		passkeys = []passkeyentity.Passkey{}
	}

	return PasskeyList{Passkeys: passkeys}
}

// CeremonyOutput is a ceremony that has begun.
type CeremonyOutput struct {
	Body PasskeyCeremony
}

// PasskeyOutput is one passkey.
type PasskeyOutput struct {
	Body passkeyentity.Passkey
}
