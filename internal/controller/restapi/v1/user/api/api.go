// Package api holds the user REST request and response types and the handler the command and query
// routes share.
package api

import (
	"log/slog"

	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Tag is the OpenAPI tag of the profile operation.
const Tag = "users"

// Handler is the user routes' buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

type Register struct {
	_ struct{} `additionalProperties:"true"`

	Username string `json:"username" minLength:"3" maxLength:"255" example:"johndoe"`
	Email    string `json:"email" format:"email" minLength:"1" example:"john@example.com"`
	Password string `json:"password" minLength:"6" example:"secret123"`
}

type Login struct {
	_ struct{} `additionalProperties:"true"`

	Email    string `json:"email" format:"email" minLength:"1" example:"john@example.com"`
	Password string `json:"password" minLength:"1" example:"secret123"`
}

// UserOutput is one user response.
type UserOutput struct {
	Body userentity.User
}
