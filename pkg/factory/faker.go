package factory

import (
	"strings"

	"github.com/brianvoe/gofakeit/v7"
)

// _passwordLen is the length of a generated password: long enough for any rule a domain sets.
const _passwordLen = 16

// Faker generates fake values. It wraps gofakeit, so only this package imports that library, as
// only pkg/flags imports an OpenFeature SDK. The same seed generates the same values in the same
// order.
type Faker struct {
	f *gofakeit.Faker
}

// NewFaker returns a Faker that generates from seed.
func NewFaker(seed uint64) *Faker {
	return &Faker{f: gofakeit.New(seed)}
}

// Username is a handle such as "Ophelia_Porter".
func (f *Faker) Username() string { return f.f.Username() }

// Email is an address such as "nadia.hughes@webster.io".
func (f *Faker) Email() string { return f.f.Email() }

// Password is a password of letters and digits, _passwordLen characters long.
func (f *Faker) Password() string {
	return f.f.Password(true, true, true, false, false, _passwordLen)
}

// Sentence is a sentence such as "Share the decision record for the case.".
func (f *Faker) Sentence() string { return f.f.Sentence() }

// Paragraph is n sentences.
func (f *Faker) Paragraph(n int) string {
	sentences := make([]string, n)
	for i := range sentences {
		sentences[i] = f.f.Sentence()
	}

	return strings.Join(sentences, " ")
}

// Words is n words, which may repeat.
func (f *Faker) Words(n int) []string {
	words := make([]string, n)
	for i := range words {
		words[i] = f.f.Word()
	}

	return words
}

// Number is an integer in [low, high].
func (f *Faker) Number(low, high int) int { return f.f.Number(low, high) }

// Float64 is a float in [low, high].
func (f *Faker) Float64(low, high float64) float64 { return f.f.Float64Range(low, high) }
