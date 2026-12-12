// Package query registers the OIDC REST queries.
package query

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/oidc/api"
	"github.com/m7medvision/go-clean-template/internal/usecase/oidc/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

type beginOIDCOutput struct {
	Body httpapi.OIDCRedirect
}

type oidcStatusOutput struct {
	Body httpapi.OIDCStatus
}

// Mount registers the OIDC queries.
func Mount(h *httpapi.Handler, api huma.API) {
	oidcStatus(h, api)
	beginOIDC(h, api)
}

func oidcStatus(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "oidc-status",
		Summary:     "SSO status",
		Description: "Whether SSO sign-in through an OpenID Connect provider is configured.",
		Method:      http.MethodGet,
		Path:        "/v1/auth/oidc",
		Tags:        []string{apidoc.AuthTag},
		Errors:      apierr.QueryErrors(),
	}, func(ctx context.Context, _ *struct{}) (*oidcStatusOutput, error) {
		enabled, err := cqrs.SendQuery(ctx, h.Queries, query.GetOIDCStatus{})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "oidcStatus")
		}

		return &oidcStatusOutput{Body: httpapi.OIDCStatus{Enabled: enabled}}, nil
	})
}

func beginOIDC(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "begin-oidc",
		Summary:     "Begin SSO sign-in",
		Description: "Start an SSO sign-in. Keep `ceremony_token` for this tab, send the browser to " +
			"`url`, and finish with the code and state the provider sends back to /sso/callback.",
		Method: http.MethodPost,
		Path:   "/v1/auth/oidc/begin",
		Tags:   []string{apidoc.AuthTag},
		Errors: apierr.QueryErrors(http.StatusNotFound, http.StatusBadGateway),
	}, func(ctx context.Context, _ *struct{}) (*beginOIDCOutput, error) {
		started, err := cqrs.SendQuery(ctx, h.Queries, query.BeginOIDCLogin{})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "beginOIDC")
		}

		return &beginOIDCOutput{Body: httpapi.OIDCRedirect{URL: started.AuthURL, CeremonyToken: started.Token}}, nil
	})
}
