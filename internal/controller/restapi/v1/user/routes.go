// Package user serves the v1 sign-up, password sign-in and profile operations over REST.
package user

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/user/api"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/user/command"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/user/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

func NewRoutes(api huma.API, b cqrs.Buses, l *slog.Logger) {
	h := &httpapi.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	command.Mount(h, api)
	query.Mount(h, api)
}
