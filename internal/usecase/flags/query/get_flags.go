// Package query holds the flags domain's query: the flags as the caller sees them.
package query

import (
	"context"

	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/flags"
)

// GetFlags reads every flag for UserID, with the values the handlers that check them use.
type GetFlags struct {
	cqrs.Query[flagentity.FlagValues]

	UserID string
}

type GetFlagsHandler struct {
	Flags *flags.Client
}

func (h GetFlagsHandler) Handle(ctx context.Context, q GetFlags) (flagentity.FlagValues, error) {
	f := flagentity.FlagTaskAttributes()

	return flagentity.FlagValues{TaskAttributes: h.Flags.Bool(ctx, f.Key, f.Default, q.UserID)}, nil
}
