package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/m7medvision/go-clean-template/config"
	"github.com/m7medvision/go-clean-template/internal/app"
	userfactory "github.com/m7medvision/go-clean-template/internal/factory/user"
	"github.com/m7medvision/go-clean-template/internal/seed"
	"github.com/m7medvision/go-clean-template/pkg/factory"
)

func main() {
	seedValue := flag.Uint64("seed", 1, "the faker seed: the same seed builds the same dataset")

	flag.Parse()

	// JSON on stdout, as every other line is; config may not have loaded, so at info.
	l := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, *seedValue, l)

	stop()

	if err != nil {
		l.Error("seed stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, seedValue uint64, l *slog.Logger) error {
	cfg, err := config.NewConfig()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	l.Info("seeding", "database", target(cfg.PG.URL))

	if err := app.Seed(ctx, cfg, seed.All(factory.NewFaker(seedValue))); err != nil {
		return err
	}

	l.Info("seed complete", "email", userfactory.DemoEmail, "password", userfactory.DemoPassword)

	return nil
}

// target names the database rawURL points at, without its credentials.
func target(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "the database PG_URL names"
	}

	return u.Host + u.Path
}
