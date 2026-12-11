// Package seed builds development data through the app's own commands, so seeded data obeys every
// rule the API enforces: a seeder sends the same messages a transport does, on the same buses.
// The dataset is idempotent, so running it twice adds nothing.
package seed

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/m7medvision/go-clean-template/pkg/factory"
)

// UserFinder reads a user by email, to skip one a previous run created. internal/app passes the
// user read model; a seeder never builds a repository itself.
type UserFinder interface {
	ByEmail(ctx context.Context, email string) (entity.User, error)
}

// Env is what a seeder runs against.
type Env struct {
	Buses  cqrs.Buses
	Users  UserFinder
	Logger *slog.Logger
}

// Seeder is one named step of the dataset.
type Seeder struct {
	Name string
	Run  func(ctx context.Context, env Env) error
}

// dataset is what the seeders share: the faker every fake value comes from, and the users the
// users seeder made or found, whose tasks the tasks seeder makes.
type dataset struct {
	faker   *factory.Faker
	userIDs []string
}

// All lists the seeders of the development dataset, in the order they run: users first, then the
// tasks of the users it made or found. f makes every fake value, so the same seed builds the same
// dataset.
func All(f *factory.Faker) []Seeder {
	d := &dataset{faker: f}

	return []Seeder{
		{Name: "users", Run: d.users},
		{Name: "tasks", Run: d.tasks},
	}
}

// Run runs seeders in order and stops at the first that fails.
func Run(ctx context.Context, env Env, seeders []Seeder) error {
	for _, s := range seeders {
		if err := s.Run(ctx, env); err != nil {
			return fmt.Errorf("seed - %s: %w", s.Name, err)
		}
	}

	return nil
}
