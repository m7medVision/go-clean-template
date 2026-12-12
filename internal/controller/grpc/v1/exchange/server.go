// Package exchange serves ExchangeService (docs/proto/v1/exchange.proto) over gRPC.
package exchange

import (
	"context"
	"log/slog"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/exchange/api"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/exchange/command"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Server is ExchangeService. Each method forwards to the command or query handler: the unimplemented
// server already declares every method, so embedding both handlers would make those selectors
// ambiguous.
type Server struct {
	v1.UnimplementedExchangeServiceServer

	commands command.Handler
	queries  query.Handler
}

func New(b cqrs.Buses, l *slog.Logger) v1.ExchangeServiceServer {
	h := &api.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	return &Server{
		commands: command.Handler{Handler: h},
		queries:  query.Handler{Handler: h},
	}
}

func (s *Server) Convert(ctx context.Context, req *v1.ConvertRequest) (*v1.ConversionResponse, error) {
	return s.commands.Convert(ctx, req)
}

func (s *Server) GetHistory(ctx context.Context, req *v1.GetExchangeHistoryRequest) (*v1.ExchangeHistoryResponse, error) {
	return s.queries.GetHistory(ctx, req)
}
