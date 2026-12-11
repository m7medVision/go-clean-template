// Package factory builds the messages a seeder or a test sends, with fake values, and sends them
// on the command bus. It knows no domain: a factory is defined for one message type, beside the
// code that sends it.
package factory

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// Definition builds a message with fake values. It fills every field the message needs; a caller
// changes what it cares about with states.
type Definition[M any] func(f *Faker) M

// State changes a message a Definition built. States run in the order they are given, after the
// definition, so a later one wins.
type State[M any] func(f *Faker, m *M)

// Factory builds messages of type M and sends them on the command bus, which answers R.
type Factory[M cqrs.CommandOf[R], R any] struct {
	faker  *Faker
	build  Definition[M]
	states []State[M]
}

// New returns a factory that builds with build. The message type embeds cqrs.Command[R], as every
// command does, so both are inferred from build's result.
func New[M cqrs.CommandOf[R], R any](f *Faker, build Definition[M]) *Factory[M, R] {
	return &Factory[M, R]{faker: f, build: build}
}

// With returns a copy of f that applies states after its own. f is left as it was.
func (f *Factory[M, R]) With(states ...State[M]) *Factory[M, R] {
	return &Factory[M, R]{faker: f.faker, build: f.build, states: slices.Concat(f.states, states)}
}

// Make builds a message without sending it.
func (f *Factory[M, R]) Make(states ...State[M]) M {
	m := f.build(f.faker)

	for _, s := range slices.Concat(f.states, states) {
		s(f.faker, &m)
	}

	return m
}

// Create builds a message and sends it on b, and answers what the handler answered.
func (f *Factory[M, R]) Create(ctx context.Context, b *cqrs.Commands, states ...State[M]) (R, error) {
	r, err := cqrs.SendCommand[M, R](ctx, b, f.Make(states...))
	if err != nil {
		var zero R

		return zero, fmt.Errorf("factory - Create %s: %w", reflect.TypeFor[M]().Name(), err)
	}

	return r, nil
}

// CreateMany creates n messages, each with fake values of its own, and stops at the first that
// fails.
func (f *Factory[M, R]) CreateMany(ctx context.Context, b *cqrs.Commands, n int, states ...State[M]) ([]R, error) {
	rs := make([]R, 0, n)

	for range n {
		r, err := f.Create(ctx, b, states...)
		if err != nil {
			return nil, err
		}

		rs = append(rs, r)
	}

	return rs, nil
}
