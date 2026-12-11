package factory_test

import (
	"net/mail"
	"testing"
	"unicode/utf8"

	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_draws     = 50
	_seeds     = 20
	_minHandle = 3
	_maxHandle = 255
)

// draw is every value one faker generates, in the order it generates them.
type draw struct {
	username, email, password, sentence, paragraph string
	words                                          []string
	number                                         int
	float                                          float64
}

func draws(f *factory.Faker) []draw {
	ds := make([]draw, _draws)

	for i := range ds {
		ds[i] = draw{
			username: f.Username(), email: f.Email(), password: f.Password(),
			sentence: f.Sentence(), paragraph: f.Paragraph(2), words: f.Words(3),
			number: f.Number(1, 5), float: f.Float64(0.5, 40),
		}
	}

	return ds
}

func TestTheSameSeedGeneratesTheSameValues(t *testing.T) {
	t.Parallel()

	assert.Equal(t, draws(factory.NewFaker(1)), draws(factory.NewFaker(1)))
}

func TestDifferentSeedsGenerateDifferentValues(t *testing.T) {
	t.Parallel()

	assert.NotEqual(t, draws(factory.NewFaker(1)), draws(factory.NewFaker(2)))
}

func TestGeneratedValuesHaveTheShapeADomainCanValidate(t *testing.T) {
	t.Parallel()

	for seed := uint64(1); seed <= _seeds; seed++ {
		for _, d := range draws(factory.NewFaker(seed)) {
			addr, err := mail.ParseAddress(d.email)
			require.NoError(t, err, "seed %d: %q", seed, d.email)
			assert.Empty(t, addr.Name, "seed %d: %q has a display name", seed, d.email)
			assert.Equal(t, d.email, addr.Address)

			assert.GreaterOrEqual(t, utf8.RuneCountInString(d.username), _minHandle, "seed %d", seed)
			assert.LessOrEqual(t, utf8.RuneCountInString(d.username), _maxHandle, "seed %d", seed)

			assert.Regexp(t, `^[A-Za-z0-9]{16}$`, d.password, "seed %d", seed)
			assert.NotEmpty(t, d.sentence, "seed %d", seed)
			assert.NotEmpty(t, d.paragraph, "seed %d", seed)

			require.Len(t, d.words, 3, "seed %d", seed)

			for _, w := range d.words {
				assert.NotEmpty(t, w, "seed %d", seed)
			}

			assert.GreaterOrEqual(t, d.number, 1, "seed %d", seed)
			assert.LessOrEqual(t, d.number, 5, "seed %d", seed)
			assert.GreaterOrEqual(t, d.float, 0.5, "seed %d", seed)
			assert.LessOrEqual(t, d.float, 40.0, "seed %d", seed)
		}
	}
}

func TestParagraphJoinsItsSentences(t *testing.T) {
	t.Parallel()

	joined, apart := factory.NewFaker(1), factory.NewFaker(1)

	assert.Equal(t, apart.Sentence()+" "+apart.Sentence(), joined.Paragraph(2))
}
