package integration_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/goccy/go-json"
	"github.com/m7medvision/go-clean-template/config"
	protov1 "github.com/m7medvision/go-clean-template/docs/proto/v1"
	"github.com/m7medvision/go-clean-template/internal/app"
	userfactory "github.com/m7medvision/go-clean-template/internal/factory/user"
	"github.com/m7medvision/go-clean-template/internal/seed"
	"github.com/m7medvision/go-clean-template/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// _seededTasks is how many tasks the dataset gives each user it makes.
const _seededTasks = 12

// The dataset goes through the app's own commands, so it writes events the worker projects. A
// second run finds every account and every user's tasks, and writes nothing. The demo account it
// prints signs in, and its tasks are listed over REST and gRPC.
func TestSeedIsIdempotent(t *testing.T) {
	cfg := seedConfig(t)

	before := countEvents(t)
	require.NoError(t, app.Seed(t.Context(), cfg, seed.All(factory.NewFaker(1))))
	seeded := countEvents(t)
	require.NoError(t, app.Seed(t.Context(), cfg, seed.All(factory.NewFaker(1))))

	assert.Greater(t, seeded, before)
	assert.Equal(t, seeded, countEvents(t), "the second run created events")

	requireSeededTasks(t, loginUser(t, userfactory.DemoEmail, userfactory.DemoPassword))
}

// seedConfig is the app's configuration from the environment the suite runs in, with the settings
// a container leaves out. Tracing is off: the seed is over before a span could reach a collector.
func seedConfig(t *testing.T) *config.Config {
	t.Helper()

	t.Setenv("TRACING_ENABLED", "false")

	for name, value := range map[string]string{
		"APP_NAME": "go-clean-template", "APP_VERSION": "test", "LOG_LEVEL": "info",
		"PG_POOL_MAX": "2", "JWT_SECRET": "integration-test",
	} {
		if os.Getenv(name) == "" {
			t.Setenv(name, value)
		}
	}

	// make exports FEATURE_FLAGS_FILE relative to the repository root. This package's tests run
	// in integration-test/, so a relative path is joined onto the repository root before Seed opens it.
	if file := os.Getenv("FEATURE_FLAGS_FILE"); file != "" && !filepath.IsAbs(file) {
		t.Setenv("FEATURE_FLAGS_FILE", filepath.Join(repoRoot(t), file))
	}

	cfg, err := config.NewConfig()
	require.NoError(t, err)

	return cfg
}

// countEvents is how many events the store holds.
func countEvents(t *testing.T) int {
	t.Helper()

	var n int

	pg := newPostgres(t)
	require.NoError(t, pg.Executor(t.Context()).QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(&n))

	return n
}

// requireSeededTasks fails the test unless token's account has the dataset's tasks over REST and
// gRPC.
func requireSeededTasks(t *testing.T, token string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), requestTimeout)
	defer cancel()

	resp, err := doAuthenticatedRequest(ctx, http.MethodGet, basePathV1+"/tasks", http.NoBody, token)
	if err != nil {
		t.Fatalf("GET /v1/tasks: %v", err)
	}

	defer resp.Body.Close()

	var list struct {
		Total int `json:"total"`
	}

	if err = json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatalf("GET /v1/tasks: decode: %v", err)
	}

	assert.Equal(t, _seededTasks, list.Total, "REST lists the demo account's tasks")

	conn, err := grpc.NewClient(grpcURL, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}

	defer conn.Close()

	listed, err := protov1.NewTaskServiceClient(conn).ListTasks(grpcAuthCtx(t, token), &protov1.ListTasksRequest{Limit: 10})
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}

	assert.Equal(t, int32(_seededTasks), listed.GetTotal(), "gRPC lists the demo account's tasks")
}

// repoRoot is the repository root, the parent of this package's directory.
func repoRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	return filepath.Dir(filepath.Dir(file))
}
