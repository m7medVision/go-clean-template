// Package user serves AuthService (docs/proto/v1/auth.proto) over gRPC.
package user

import (
	"context"
	"log/slog"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/user/api"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/user/command"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/user/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Server is AuthService. Each method forwards to the command or query handler: the unimplemented
// server already declares every method, so embedding both handlers would make those selectors
// ambiguous.
type Server struct {
	v1.UnimplementedAuthServiceServer

	commands command.Handler
	queries  query.Handler
}

func New(b cqrs.Buses, l *slog.Logger) v1.AuthServiceServer {
	h := &api.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	return &Server{
		commands: command.Handler{Handler: h},
		queries:  query.Handler{Handler: h},
	}
}

func (s *Server) Register(ctx context.Context, req *v1.RegisterRequest) (*v1.RegisterResponse, error) {
	return s.commands.Register(ctx, req)
}

func (s *Server) Login(ctx context.Context, req *v1.LoginRequest) (*v1.LoginResponse, error) {
	return s.queries.Login(ctx, req)
}

func (s *Server) GetProfile(ctx context.Context, req *v1.GetProfileRequest) (*v1.GetProfileResponse, error) {
	return s.queries.GetProfile(ctx, req)
}

// PublicMethods are the AuthService methods a caller reaches without a token: signing up and
// signing in. Every other method of every service needs one.
func PublicMethods() []string {
	return []string{v1.AuthService_Register_FullMethodName, v1.AuthService_Login_FullMethodName}
}
