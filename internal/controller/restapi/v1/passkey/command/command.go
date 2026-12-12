// Package command registers the passkey REST commands.
package command

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/passkey/api"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/response"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

type finishPasskeyRegistrationInput struct {
	CeremonyToken string `header:"X-Ceremony-Token" required:"true" minLength:"1" doc:"The ceremony_token from begin"`
	Name          string `query:"name" maxLength:"64" doc:"A label for the passkey; defaults to \"Passkey\""`

	Body httpapi.PasskeyCredential
}

type finishPasskeyLoginInput struct {
	CeremonyToken string `header:"X-Ceremony-Token" required:"true" minLength:"1" doc:"The ceremony_token from begin"`

	Body httpapi.PasskeyCredential
}

type finishPasskeyLoginOutput struct {
	Body response.Token
}

type renamePasskeyInput struct {
	ID   string `path:"id" example:"AQIDBA" doc:"The passkey's ID, unpadded base64url"`
	Body httpapi.RenamePasskey
}

type passkeyPathInput struct {
	ID string `path:"id" example:"AQIDBA" doc:"The passkey's ID, unpadded base64url"`
}

// Mount registers the passkey commands.
func Mount(h *httpapi.Handler, api huma.API) {
	finishPasskeyLogin(h, api)
	finishPasskeyRegistration(h, api)
	renamePasskey(h, api)
	deletePasskey(h, api)
}

func finishPasskeyRegistration(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "finish-passkey-registration",
		Summary:       "Finish adding a passkey",
		Description:   "Verify the browser's new credential against the ceremony and store it as a passkey.",
		Method:        http.MethodPost,
		Path:          "/v1/passkeys/register/finish",
		Tags:          []string{httpapi.Tag},
		DefaultStatus: http.StatusCreated,
		Security:      []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:        apierr.CommandErrors(http.StatusBadRequest, http.StatusUnauthorized, http.StatusConflict),
	}, func(ctx context.Context, input *finishPasskeyRegistrationInput) (*httpapi.PasskeyOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		written, err := cqrs.SendCommand(ctx, h.Cmds, command.FinishPasskeyRegistration{
			UserID: userID, Token: input.CeremonyToken, Name: input.Name, Body: input.Body,
		})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "finishPasskeyRegistration")
		}

		passkey, err := cqrs.SendQuery(ctx, h.Queries, query.GetPasskey{UserID: userID, ID: written.ID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "finishPasskeyRegistration")
		}

		return &httpapi.PasskeyOutput{Body: passkey}, nil
	})
}

func finishPasskeyLogin(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "finish-passkey-login",
		Summary:     "Finish passkey login",
		Description: "Verify the browser's assertion against the ceremony and get a JWT token. " +
			"A ceremony completes once; finishing it again is a conflict.",
		Method: http.MethodPost,
		Path:   "/v1/auth/passkey/finish",
		Tags:   []string{apidoc.AuthTag},
		Errors: apierr.CommandErrors(http.StatusBadRequest, http.StatusUnauthorized, http.StatusConflict),
	}, func(ctx context.Context, input *finishPasskeyLoginInput) (*finishPasskeyLoginOutput, error) {
		signedIn, err := cqrs.SendCommand(ctx, h.Cmds,
			command.FinishPasskeyLogin{Token: input.CeremonyToken, Body: input.Body})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "finishPasskeyLogin")
		}

		return &finishPasskeyLoginOutput{Body: response.Token{Token: signedIn.Token}}, nil
	})
}

func renamePasskey(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "rename-passkey",
		Summary:     "Rename a passkey",
		Description: "Rename one of the current user's passkeys. Another user's passkey is not found.",
		Method:      http.MethodPatch,
		Path:        "/v1/passkeys/{id}",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.CommandErrors(http.StatusUnauthorized, http.StatusNotFound),
	}, func(ctx context.Context, input *renamePasskeyInput) (*httpapi.PasskeyOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		written, err := cqrs.SendCommand(ctx, h.Cmds,
			command.RenamePasskey{UserID: userID, ID: input.ID, Name: input.Body.Name})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "renamePasskey")
		}

		passkey, err := cqrs.SendQuery(ctx, h.Queries, query.GetPasskey{UserID: userID, ID: written.ID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "renamePasskey")
		}

		return &httpapi.PasskeyOutput{Body: passkey}, nil
	})
}

func deletePasskey(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "delete-passkey",
		Summary:     "Delete a passkey",
		Description: "Delete one of the current user's passkeys; it can no longer sign in. " +
			"Another user's passkey is not found.",
		Method:        http.MethodDelete,
		Path:          "/v1/passkeys/{id}",
		Tags:          []string{httpapi.Tag},
		Security:      []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		DefaultStatus: http.StatusNoContent,
		Errors:        apierr.CommandErrors(http.StatusUnauthorized, http.StatusNotFound),
	}, func(ctx context.Context, input *passkeyPathInput) (*struct{}, error) {
		userID := authn.MustCaller(ctx).UserID

		_, err := cqrs.SendCommand(ctx, h.Cmds, command.DeletePasskey{UserID: userID, ID: input.ID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "deletePasskey")
		}

		return &struct{}{}, nil
	})
}
