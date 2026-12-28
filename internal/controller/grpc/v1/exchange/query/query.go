// Package query is the exchange gRPC queries.
package query

import (
	"context"

	v1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/controller/authn"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/exchange/api"
	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/usecase/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Handler serves the exchange queries. The server embeds it.
type Handler struct {
	*api.Handler
}

func (h *Handler) GetHistory(
	ctx context.Context, req *v1.GetExchangeHistoryRequest,
) (*v1.ExchangeHistoryResponse, error) {
	userID := authn.MustCaller(ctx).UserID

	history, err := cqrs.SendQuery(ctx, h.Queries,
		query.GetExchangeHistory{
			UserID: userID, Search: req.GetSearch(), Limit: int(req.GetLimit()), Offset: int(req.GetOffset()),
		})
	if err != nil {
		return nil, rpcerr.Status(ctx, h.Log, err, "GetHistory")
	}

	return api.NewExchangeHistoryResponse(history), nil
}
