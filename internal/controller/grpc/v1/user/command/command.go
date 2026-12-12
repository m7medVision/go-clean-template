// Package command is the auth gRPC commands.
package command

import (
	"context"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/user/api"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler serves the auth commands. The server embeds it.
type Handler struct {
	*api.Handler
}

func (h *Handler) Register(ctx context.Context, req *v1.RegisterRequest) (*v1.RegisterResponse, error) {
	written, err := cqrs.SendCommand(ctx, h.Cmds, command.RegisterUser{
		Username: req.GetUsername(), Email: req.GetEmail(), Password: req.GetPassword(),
	})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "Register")
	}

	user, err := cqrs.SendQuery(ctx, h.Queries, query.GetUser{UserID: written.ID})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "Register")
	}

	return api.NewUserResponse[v1.RegisterResponse](&user), nil
}
