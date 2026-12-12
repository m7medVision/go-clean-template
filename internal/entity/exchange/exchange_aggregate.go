package exchange

import (
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
)

func ConversionStreamID(id string) string {
	return "conversion-" + id
}

// ConversionAggregate is one conversion on the write side. A conversion never changes once made,
// so its stream holds its one event.
type ConversionAggregate struct {
	entity.AggregateBase

	id string
}

// NewConversionAggregate records userID's conversion c, validated and with its rate applied.
func NewConversionAggregate(id, userID string, c *Conversion, at time.Time) *ConversionAggregate {
	a := &ConversionAggregate{}
	entity.Record(a, CurrencyConverted{
		ConversionID: id, UserID: userID, From: c.From, To: c.To,
		Amount: c.Amount, Rate: c.Rate, Result: c.Result, RateDate: c.RateDate, At: at,
	})

	return a
}

// ImportConversionAggregate records a conversion stored before conversions stored events.
func ImportConversionAggregate(id, userID string, c *Conversion, createdAt time.Time) *ConversionAggregate {
	a := &ConversionAggregate{}
	entity.Record(a, ConversionImported{
		ConversionID: id, UserID: userID, From: c.From, To: c.To,
		Amount: c.Amount, Rate: c.Rate, Result: c.Result, RateDate: c.RateDate, CreatedAt: createdAt,
	})

	return a
}

func (a *ConversionAggregate) StreamID() string {
	return ConversionStreamID(a.id)
}

func (a *ConversionAggregate) ID() string {
	return a.id
}

func (a *ConversionAggregate) Apply(e entity.Event) {
	switch ev := e.(type) {
	case CurrencyConverted:
		a.id = ev.ConversionID
	case ConversionImported:
		a.id = ev.ConversionID
	}
}
