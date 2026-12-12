// Package exchange serves the v1 currency conversion operations over REST.
package exchange

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/exchange/api"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/exchange/command"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/exchange/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

func NewRoutes(api huma.API, b cqrs.Buses, l *slog.Logger) {
	h := &httpapi.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	command.Mount(h, api)
	query.Mount(h, api)
}
