// Package api holds the exchange REST request and response types and the handler the command and
// query routes share.
package api

import (
	"log/slog"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Tag is the OpenAPI tag of the exchange operations.
const Tag = "exchange"

// Handler is the exchange routes' buses and logger.
type Handler struct {
	Cmds    *cqrs.Commands
	Queries *cqrs.Queries
	Log     *slog.Logger
}

// Convert carries the amount as a decimal string, so it never passes through a float. Code case and
// "from != to" are domain rules, checked by the entity.
type Convert struct {
	_ struct{} `additionalProperties:"true"`

	From   string `json:"from" pattern:"^[A-Za-z]{3}$" example:"EUR"`
	To     string `json:"to" pattern:"^[A-Za-z]{3}$" example:"USD"`
	Amount string `json:"amount" pattern:"^[0-9]{1,15}(\\.[0-9]{1,8})?$" example:"100.10"`
}

// Conversion is exchangeentity.Conversion with its decimals as strings: decimal.Decimal has no schema of
// its own, and a JSON number would lose precision in most clients.
type Conversion struct {
	From     string `json:"from"      example:"EUR"`
	To       string `json:"to"        example:"USD"`
	Amount   string `json:"amount"    example:"100.1"`
	Rate     string `json:"rate"      example:"1.1225"`
	Result   string `json:"result"    example:"112.36"`
	RateDate string `json:"rate_date" example:"2026-10-19" format:"date"`
}

type ExchangeHistory struct {
	History []Conversion `json:"history"`
	Total   int          `json:"total" example:"42"`
}

func NewConversion(c *exchangeentity.Conversion) Conversion {
	return Conversion{
		From:     c.From,
		To:       c.To,
		Amount:   c.Amount.String(),
		Rate:     c.Rate.String(),
		Result:   c.ResultString(),
		RateDate: c.RateDate.Format(time.DateOnly),
	}
}

func NewExchangeHistory(h entity.List[exchangeentity.Conversion]) ExchangeHistory {
	history := make([]Conversion, 0, len(h.Items))
	for i := range h.Items {
		history = append(history, NewConversion(&h.Items[i]))
	}

	return ExchangeHistory{History: history, Total: h.Total}
}
