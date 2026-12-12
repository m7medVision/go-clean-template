package migrate_test

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/m7medvision/go-clean-template/pkg/migrate"
	"github.com/stretchr/testify/require"
)

func TestOpenFails(t *testing.T) {
	t.Parallel()

	for name, url := range map[string]string{
		"an unparsable URL":             "postgres://%zz",
		"an address nothing listens on": "postgres://127.0.0.1:1/db?connect_timeout=1",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			defer cancel()

			_, err := migrate.Open(ctx, url, fstest.MapFS{})
			require.Error(t, err)
		})
	}
}
