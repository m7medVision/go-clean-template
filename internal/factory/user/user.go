// Package user builds the user domain's creating commands with fake values, for seeders and tests.
// It imports its domain's command package for the message types, the entity and pkg/factory, as a
// controller does, and nothing else.
package user

import (
	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/usecase/user/command"
	"github.com/m7medvision/go-clean-template/pkg/factory"
)

// The demo account's credentials, which cmd/seed prints. The password is meant to be public: it
// exists so a developer can sign in to seeded data.
const (
	DemoUsername = "demo"
	DemoEmail    = "demo@example.com"
	DemoPassword = "password123"
)

// User builds a RegisterUser command with fake values.
func User(f *factory.Faker) *factory.Factory[command.RegisterUser, entity.Written] {
	return factory.New(f, func(f *factory.Faker) command.RegisterUser {
		return command.RegisterUser{
			Username: f.Username(),
			Email:    f.Email(),
			Password: f.Password(),
		}
	})
}

// DemoAccount makes the user the demo account.
func DemoAccount() factory.State[command.RegisterUser] {
	return func(_ *factory.Faker, u *command.RegisterUser) {
		u.Username, u.Email, u.Password = DemoUsername, DemoEmail, DemoPassword
	}
}
