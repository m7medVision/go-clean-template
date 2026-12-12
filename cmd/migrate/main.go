// Command migrate generates and applies the ant migrations of the application's models. It is ant's
// own migrate command with this project's directory and DSN: `go run ./cmd/migrate help` lists
// every command.
package main

import (
	"os"

	_ "github.com/jackc/pgx/v5/stdlib" // the driver ant's pool runs on
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"
)

// _migrationsDir holds the versions and code folders the commands read and write.
const _migrationsDir = "internal/app/migrations"

func main() {
	migrate.Main[models.AppDB](postgres.Dialect, migrate.Config{
		Dir: _migrationsDir,
		DSN: os.Getenv("PG_URL"),
	})
}
