// Package passkey serves the v1 passkey sign-in and passkey management operations over REST.
package passkey

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/passkey/api"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/passkey/command"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/passkey/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

func NewRoutes(api huma.API, b cqrs.Buses, l *slog.Logger) {
	h := &httpapi.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	query.Mount(h, api)
	command.Mount(h, api)
}
