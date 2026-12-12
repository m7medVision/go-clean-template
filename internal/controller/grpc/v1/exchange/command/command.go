// Package command is the exchange gRPC commands.
package command

import (
	"context"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/exchange/api"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler serves the exchange commands. The server embeds it.
type Handler struct {
	*api.Handler
}

func (h *Handler) Convert(ctx context.Context, req *v1.ConvertRequest) (*v1.ConversionResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	written, err := cqrs.SendCommand(ctx, h.Cmds, command.ConvertCurrency{
		UserID: userID, From: req.GetFrom(), To: req.GetTo(), Amount: req.GetAmount(),
	})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "Convert")
	}

	conversion, err := cqrs.SendQuery(ctx, h.Queries,
		query.GetConversion{UserID: userID, ConversionID: written.ID})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "Convert")
	}

	return api.NewConversionResponse(&conversion), nil
}
