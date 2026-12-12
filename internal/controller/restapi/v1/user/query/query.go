// Package query registers the user REST queries.
package query

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apidoc"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/response"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/user/api"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

type loginInput struct {
	Body httpapi.Login
}

type loginOutput struct {
	Body response.Token
}

// Mount registers the user queries.
func Mount(h *httpapi.Handler, api huma.API) {
	login(h, api)
	profile(h, api)
}

func login(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "login",
		Summary:     "Login",
		Description: "Authenticate user and get JWT token",
		Method:      http.MethodPost,
		Path:        "/v1/auth/login",
		Tags:        []string{apidoc.AuthTag},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized, http.StatusTooManyRequests),
	}, func(ctx context.Context, input *loginInput) (*loginOutput, error) {
		signedIn, err := cqrs.SendQuery(ctx, h.Queries, query.LogIn{Email: input.Body.Email, Password: input.Body.Password})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "login")
		}

		return &loginOutput{Body: response.Token{Token: signedIn.Token}}, nil
	})
}

func profile(h *httpapi.Handler, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "profile",
		Summary:     "Get profile",
		Description: "Get current user profile",
		Method:      http.MethodGet,
		Path:        "/v1/user/profile",
		Tags:        []string{httpapi.Tag},
		Security:    []map[string][]string{{apidoc.BearerAuthScheme: {}}},
		Errors:      apierr.QueryErrors(http.StatusUnauthorized, http.StatusNotFound),
	}, func(ctx context.Context, _ *struct{}) (*httpapi.UserOutput, error) {
		userID := authn.MustCaller(ctx).UserID

		user, err := cqrs.SendQuery(ctx, h.Queries, query.GetUser{UserID: userID})
		if err != nil {
			return nil, apierr.Problem(ctx, h.Log, err, "profile")
		}

		return &httpapi.UserOutput{Body: user}, nil
	})
}
