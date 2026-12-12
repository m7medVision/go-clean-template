// Package api holds the auth gRPC response constructor and the handler the command and query
// methods share.
package api

import (
	"log/slog"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/response"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler is the auth service's buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

// NewUserResponse is user as Register and GetProfile answer it. Their two messages have the same
// fields, so one converts to the other; the proto keeps both names, which clients compile against.
func NewUserResponse[T v1.RegisterResponse | v1.GetProfileResponse](user *userentity.User) *T {
	resp := T(v1.RegisterResponse{
		Id:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		CreatedAt: response.Time(user.CreatedAt),
		UpdatedAt: response.Time(user.UpdatedAt),
	})

	return &resp
}
