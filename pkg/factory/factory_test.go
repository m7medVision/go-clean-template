package factory_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errHandler = errors.New("handler failed")

// written is what createThing answers, as entity.Written is for the domain's commands.
type written struct {
	ID string
}

// createThing is a command as the domain's are: it embeds cqrs.Command with its result.
type createThing struct {
	cqrs.Command[written]

	Title string
	Owner string
	Trail string
}

func thing() *factory.Factory[createThing, written] {
	return factory.New(factory.NewFaker(1), func(f *factory.Faker) createThing {
		return createThing{Title: f.Sentence(), Trail: "definition"}
	})
}

// trail appends s to the trail, so the order the states ran in can be read off it.
func trail(s string) factory.State[createThing] {
	return func(_ *factory.Faker, c *createThing) { c.Trail += " " + s }
}

func ownedBy(owner string) factory.State[createThing] {
	return func(_ *factory.Faker, c *createThing) { c.Owner = owner }
}

// counting handles createThing, answering the number of the call, and failing at call failAt when
// that is not 0.
func counting(calls *int, failAt int) cqrs.Handler[createThing, written] {
	return cqrs.HandlerFunc[createThing, written](func(context.Context, createThing) (written, error) {
		*calls++

		if *calls == failAt {
			return written{}, errHandler
		}

		return written{ID: strconv.Itoa(*calls)}, nil
	})
}

func TestMakeAppliesTheDefinitionThenTheStatesInOrder(t *testing.T) {
	t.Parallel()

	cmd := thing().With(trail("factory")).Make(trail("call"), ownedBy("user-1"))

	assert.Equal(t, "definition factory call", cmd.Trail)
	assert.Equal(t, "user-1", cmd.Owner)
	assert.NotEmpty(t, cmd.Title)
}

func TestWithLeavesTheFactoryAsItWas(t *testing.T) {
	t.Parallel()

	f := thing()
	withOwner := f.With(ownedBy("user-1"))

	assert.Empty(t, f.Make().Owner)
	assert.Equal(t, "user-1", withOwner.Make().Owner)
}

func TestMakeBuildsANewMessageEachTime(t *testing.T) {
	t.Parallel()

	f := thing()

	assert.NotEqual(t, f.Make().Title, f.Make().Title)
}

func TestCreateSendsTheBuiltMessageAndAnswersTheHandler(t *testing.T) {
	t.Parallel()

	var got createThing

	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, cqrs.HandlerFunc[createThing, written](
		func(_ context.Context, cmd createThing) (written, error) {
			got = cmd

			return written{ID: "thing-1"}, nil
		}))

	w, err := thing().Create(t.Context(), cmds, ownedBy("user-1"))

	require.NoError(t, err)
	assert.Equal(t, written{ID: "thing-1"}, w)
	assert.Equal(t, "user-1", got.Owner)
	assert.Equal(t, "definition", got.Trail)
}

func TestCreateReturnsAHandlerErrorWithAZeroResult(t *testing.T) {
	t.Parallel()

	var calls int

	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, counting(&calls, 1))

	w, err := thing().Create(t.Context(), cmds)

	require.ErrorIs(t, err, errHandler)
	assert.Equal(t, written{}, w)
	assert.Contains(t, err.Error(), "createThing", "the error names the message that failed")
}

func TestCreateWithoutAHandlerIsErrNoHandler(t *testing.T) {
	t.Parallel()

	_, err := thing().Create(t.Context(), cqrs.NewCommands())

	require.ErrorIs(t, err, cqrs.ErrNoHandler)
}

func TestCreateManyCreatesEachWithValuesOfItsOwn(t *testing.T) {
	t.Parallel()

	var (
		calls  int
		titles []string
	)

	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, cqrs.HandlerFunc[createThing, written](
		func(_ context.Context, cmd createThing) (written, error) {
			calls++

			titles = append(titles, cmd.Title)

			return written{ID: strconv.Itoa(calls)}, nil
		}))

	rs, err := thing().CreateMany(t.Context(), cmds, 3)

	require.NoError(t, err)
	assert.Equal(t, []written{{ID: "1"}, {ID: "2"}, {ID: "3"}}, rs)
	assert.NotEqual(t, titles[0], titles[1])
	assert.NotEqual(t, titles[1], titles[2])
}

func TestCreateManyStopsAtTheFirstError(t *testing.T) {
	t.Parallel()

	var calls int

	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, counting(&calls, 2))

	rs, err := thing().CreateMany(t.Context(), cmds, 3)

	require.ErrorIs(t, err, errHandler)
	assert.Nil(t, rs)
	assert.Equal(t, 2, calls)
}
