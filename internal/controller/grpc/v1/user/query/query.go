// Package query is the auth gRPC queries.
package query

import (
	"context"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/user/api"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler serves the auth queries. The server embeds it.
type Handler struct {
	*api.Handler
}

func (h *Handler) Login(ctx context.Context, req *v1.LoginRequest) (*v1.LoginResponse, error) {
	signedIn, err := cqrs.SendQuery(ctx, h.Queries, query.LogIn{Email: req.GetEmail(), Password: req.GetPassword()})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "Login")
	}

	return &v1.LoginResponse{Token: signedIn.Token}, nil
}

func (h *Handler) GetProfile(ctx context.Context, _ *v1.GetProfileRequest) (*v1.GetProfileResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	user, err := cqrs.SendQuery(ctx, h.Queries, query.GetUser{UserID: userID})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "GetProfile")
	}

	return api.NewUserResponse[v1.GetProfileResponse](&user), nil
}
