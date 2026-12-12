package entity_test

import (
	"testing"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/stretchr/testify/assert"
)

// outside lives in another package, which is where domain aggregates move. It can implement
// Aggregate only because Base is exported. version and pending stay unexported, so Record is
// still the only way to queue an event.
type outside struct {
	entity.AggregateBase

	id string
	n  int
}

func (o *outside) StreamID() string { return "outside-" + o.id }

func (o *outside) Apply(e entity.Event) {
	if ev, ok := e.(countedOutside); ok {
		o.n += ev.By
	}
}

type countedOutside struct{ By int }

func (countedOutside) EventType() string  { return "CountedOutside" }
func (countedOutside) SchemaVersion() int { return 1 }

func TestAggregateFromAnotherPackageRecordsThroughBase(t *testing.T) {
	t.Parallel()

	o := &outside{id: "o1"}

	entity.Record(o, countedOutside{By: 2})

	assert.Equal(t, 2, o.n)
	assert.Equal(t, []entity.Event{countedOutside{By: 2}}, o.Pending())
	assert.Same(t, &o.AggregateBase, o.Base())
}
