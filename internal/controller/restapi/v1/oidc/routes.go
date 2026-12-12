// Package oidc serves the v1 SSO status and sign-in operations over REST.
package oidc

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	httpapi "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/oidc/api"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/oidc/command"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/oidc/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

func NewRoutes(api huma.API, b cqrs.Buses, l *slog.Logger) {
	h := &httpapi.Handler{Cmds: b.Commands, Queries: b.Queries, Log: l}

	query.Mount(h, api)
	command.Mount(h, api)
}
