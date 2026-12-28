// Package query holds the exchange domain's queries, one file each, with their handlers. They read
// only the exchange read model.
package query

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	exchangerepo "github.com/m7medvision/go-clean-template/internal/repo/exchange"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// GetExchangeHistory reads one page of UserID's conversions, newest first.
type GetExchangeHistory struct {
	cqrs.Query[entity.List[exchangeentity.Conversion]]
	entity.Page

	UserID string
	Search string
}

func (q GetExchangeHistory) Validate() error {
	if utf8.RuneCountInString(strings.TrimSpace(q.Search)) > exchangeentity.MaxExchangeSearchLen {
		return exchangeentity.ErrInvalidExchangeSearch
	}

	return q.Page.Validate()
}

type GetExchangeHistoryHandler struct {
	Exchanges exchangerepo.ExchangeReadModel
}

func (h GetExchangeHistoryHandler) Handle(ctx context.Context, q GetExchangeHistory) (entity.List[exchangeentity.Conversion], error) {
	history, err := h.Exchanges.History(ctx, q.UserID, strings.TrimSpace(q.Search), q.Page)
	if err != nil {
		return entity.List[exchangeentity.Conversion]{}, fmt.Errorf("GetExchangeHistory - h.Exchanges.History: %w", err)
	}

	return history, nil
}
