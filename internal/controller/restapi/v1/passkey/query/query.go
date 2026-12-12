// Package query registers the passkey REST queries.
package query

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/passkey/api"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

type listPasskeysOutput struct {
	Body httpapi.PasskeyList
}

// Mount registers the passkey queries.
func Mount(h *httpapi.Handler, api huma.API) {
	beginPasskeyLogin(h, api)
	beginPasskeyRegistration(h, api)
	listPasskeys(h, api)
}

func beginPasskeyRegistration(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "begin-passkey-registration",
		Summary:     "Begin adding a passkey",
		Description: "Start a WebAuthn registration ceremony for the current user. Pass `options` to " +
			"navigator.credentials.create and send the result to finish with `ceremony_token` in the " +
			"X-Ceremony-Token header. The caller must have signed in recently (WEBAUTHN_REAUTH_MAX_AGE); " +
			"otherwise the answer is a 401 whose detail is \"" + passkeyentity.ErrPasskeyReauthRequired.Error() +
			"\": sign in again and retry.",
		Method:   http.MethodPost,
		Path:     "/v1/passkeys/register/begin",
		Tags:     []string{httpapi.Tag},
		Security: []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:   apierr.QueryErrors(http.StatusUnauthorized, http.StatusNotFound),
	}, func(ctx context.Context, _ *struct{}) (*httpapi.CeremonyOutput, error) {
		// IssuedAt is when the caller last signed in: the use case asks a stale one to sign in again.
		caller := authn.MustCaller(ctx)

		started, err := cqrs.SendQuery(ctx, h.Queries,
			query.BeginPasskeyRegistration{UserID: caller.UserID, AuthTime: caller.IssuedAt})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "beginPasskeyRegistration")
		}

		return &httpapi.CeremonyOutput{Body: httpapi.PasskeyCeremony{
			Options:       started.Options,
			CeremonyToken: started.Token,
		}}, nil
	})
}

func beginPasskeyLogin(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "begin-passkey-login",
		Summary:     "Begin passkey login",
		Description: "Start a WebAuthn login ceremony for any registered passkey. Pass `options` to " +
			"navigator.credentials.get and send the result to finish with `ceremony_token` in the " +
			"X-Ceremony-Token header.",
		Method: http.MethodPost,
		Path:   "/v1/auth/passkey/begin",
		Tags:   []string{apidoc.AuthTag},
		Errors: apierr.QueryErrors(),
	}, func(ctx context.Context, _ *struct{}) (*httpapi.CeremonyOutput, error) {
		started, err := cqrs.SendQuery(ctx, h.Queries, query.BeginPasskeyLogin{})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "beginPasskeyLogin")
		}

		return &httpapi.CeremonyOutput{Body: httpapi.PasskeyCeremony{
			Options:       started.Options,
			CeremonyToken: started.Token,
		}}, nil
	})
}

func listPasskeys(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-passkeys",
		Summary:     "List passkeys",
		Description: "List the current user's passkeys, oldest first",
		Method:      http.MethodGet,
		Path:        "/v1/passkeys",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized),
	}, func(ctx context.Context, _ *struct{}) (*listPasskeysOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		passkeys, err := cqrs.SendQuery(ctx, h.Queries, query.ListPasskeys{UserID: userID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "listPasskeys")
		}

		return &listPasskeysOutput{Body: httpapi.NewPasskeyList(passkeys)}, nil
	})
}
