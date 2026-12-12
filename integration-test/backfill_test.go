package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/eventcodec"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	persistExchangeRepo "github.com/m7medvision/go-clean-template/internal/repo/persistent/exchange"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	persistPasskeyRepo "github.com/m7medvision/go-clean-template/internal/repo/persistent/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/projection"
	persistTaskRepo "github.com/m7medvision/go-clean-template/internal/repo/persistent/task"
	persistUserRepo "github.com/m7medvision/go-clean-template/internal/repo/persistent/user"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/shopspring/decimal"
	"github.com/skudra-go/ant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errImport = errors.New("import failed")

// countingImporter counts its runs, and fails while fail is set.
type countingImporter struct {
	domain string
	runs   int
	fail   bool
}

func (c *countingImporter) Domain() string { return c.domain }

func (c *countingImporter) Import(context.Context) ([]eventstore.Import, error) {
	c.runs++
	if c.fail {
		return nil, errImport
	}

	return nil, nil
}

// renamed runs an importer under a domain no marker names yet, so the backfill runs it again
// although the app's own start has marked its domain imported.
type renamed struct {
	eventstore.Importer

	domain string
}

func (r renamed) Domain() string { return r.domain }

func newStore(t *testing.T, db *antdb.DB) repo.EventStore {
	t.Helper()

	require.NoError(t, eventstore.EnsureLock(context.Background(), db))

	return eventstore.New(db, eventcodec.New(catalog.EventTypes()), 0)
}

func marked(ctx context.Context, t *testing.T, db *antdb.DB, domain string) bool {
	t.Helper()

	done, err := db.Context(ctx).BackfillMarkers.
		Where(ant.Eq(&models.BackfillMarkers.Domain, domain)).
		Exists(ctx)
	require.NoError(t, err)

	return done
}

func TestBackfillRunsEachImporterOnce(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)
	imp := &countingImporter{domain: "test-" + uuid.NewString()}

	require.NoError(t, eventstore.Backfill(ctx, db, newStore(t, db), imp))
	require.NoError(t, eventstore.Backfill(ctx, db, newStore(t, db), imp))

	assert.Equal(t, 1, imp.runs)
	assert.True(t, marked(ctx, t, db, imp.domain))
}

func TestAFailedImportLeavesNoMarkerAndRunsAgain(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)
	imp := &countingImporter{domain: "test-" + uuid.NewString(), fail: true}

	require.ErrorIs(t, eventstore.Backfill(ctx, db, newStore(t, db), imp), errImport)
	assert.False(t, marked(ctx, t, db, imp.domain))

	imp.fail = false
	require.NoError(t, eventstore.Backfill(ctx, db, newStore(t, db), imp))
	assert.Equal(t, 2, imp.runs)
}

// A database upgraded from v0.3 kept its markers among the checkpoints: the backfill moves them to
// their own table instead of importing again, and the checkpoints keep only checkpoints.
func TestBackfillMovesTheMarkersV03KeptAmongTheCheckpoints(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)
	imp := &countingImporter{domain: "test-" + uuid.NewString()}
	name := "_backfill/" + imp.domain

	require.NoError(t, db.Context(ctx).ProjectionCheckpoints.Insert(ctx, &models.ProjectionCheckpoint{Name: name}))

	require.NoError(t, eventstore.Backfill(ctx, db, newStore(t, db), imp))

	assert.Zero(t, imp.runs, "a domain v0.3 imported is not imported again")
	assert.True(t, marked(ctx, t, db, imp.domain))

	left, err := db.Context(ctx).ProjectionCheckpoints.Where(ant.Eq(&models.ProjectionCheckpoints.Name, name)).Exists(ctx)
	require.NoError(t, err)
	assert.False(t, left)
}

// A rebuild empties the tables the importers read, so it waits until every import has run.
func TestRebuildRefusesWhileAnImportIsPending(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)
	pending := &countingImporter{domain: "test-" + uuid.NewString()}

	err := projection.Rebuild(ctx, db, "task",
		[]projection.Projector{persistTaskRepo.NewProjector(db)}, []eventstore.Importer{pending})

	require.ErrorIs(t, err, eventstore.ErrImportPending)
	assert.Contains(t, err.Error(), pending.domain)
}

// importAll runs every domain's importer against the live database through the backfill, as the
// app's first start on this code would, and waits for the projectors to pass what it appended.
func importAll(t *testing.T, db *antdb.DB) {
	t.Helper()

	ctx := context.Background()
	run := uuid.NewString()

	for _, imp := range []eventstore.Importer{
		persistTaskRepo.NewImporter(db),
		persistUserRepo.NewImporter(db),
		persistExchangeRepo.NewImporter(db),
		persistPasskeyRepo.NewImporter(db),
	} {
		again := renamed{Importer: imp, domain: "test-" + run + "/" + imp.Domain()}
		require.NoError(t, eventstore.Backfill(ctx, db, newStore(t, db), again), imp.Domain())
	}

	last := lastPosition(t, db)
	checkpoints := projection.NewCheckpoints(db)

	require.Eventually(t, func() bool {
		reached, err := checkpoints.Reached(ctx, []string{"task", "user", "exchange", "passkey"}, last)

		return err == nil && reached
	}, rebuildWait, rebuildTick, "the projectors pass the imported events")
}

// lastPosition is the position of the last event a subscriber is handed: the last one outside the
// scratch streams.
func lastPosition(t *testing.T, db *antdb.DB) int64 {
	t.Helper()

	last, err := ant.MaxOf(context.Background(),
		db.Context(context.Background()).Events.Where(ant.Not(ant.Like(&models.Events.StreamID, `\_%`))),
		&models.Events.Position)
	require.NoError(t, err)

	return last
}

func eventsOf(t *testing.T, db *antdb.DB, stream string) []string {
	t.Helper()

	rows, err := db.Context(context.Background()).Events.
		Where(ant.Eq(&models.Events.StreamID, stream)).
		OrderBy(&models.Events.StreamVersion).
		All(context.Background())
	require.NoError(t, err)

	types := make([]string, 0, len(rows))
	for _, row := range rows {
		types = append(types, row.Type)
	}

	return types
}

func claimOwner(t *testing.T, db *antdb.DB, scope, value string) string {
	t.Helper()

	row, err := db.Context(context.Background()).Claims.
		Where(ant.Eq(&models.Claims.Scope, scope), ant.Eq(&models.Claims.Value, value)).
		First(context.Background())
	require.NoError(t, err)

	return row.OwnerID
}

// writeLegacyRows writes a user with an identity, a task, a passkey and a conversion straight into
// the tables, as the app did before event sourcing.
func writeLegacyRows(t *testing.T, db *antdb.DB, userID, taskID, name string, credential []byte) {
	t.Helper()

	ctx := context.Background()
	at := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	userUUID := uuid.MustParse(userID)
	taskUUID := uuid.MustParse(taskID)
	blank := ""
	m := db.Context(ctx)

	require.NoError(t, m.Users.Insert(ctx, &models.User{
		ID: userUUID, Username: name, Email: name + "@test.com", CreatedAt: at, UpdatedAt: at,
	}))
	require.NoError(t, m.UserIdentities.Insert(ctx, &models.UserIdentity{
		Issuer: "https://legacy.example", Subject: name, UserID: userUUID,
	}))
	require.NoError(t, m.Tasks.Insert(ctx, &models.Task{
		ID: taskUUID, UserID: userUUID, Title: "old", Description: &blank, Status: taskentity.TaskStatusDone,
		CreatedAt: at, UpdatedAt: at,
	}))
	require.NoError(t, m.WebauthnCredentials.Insert(ctx, &models.WebauthnCredential{
		ID: credential, UserID: userUUID, Name: "Laptop", Credential: json.RawMessage(`{}`), CreatedAt: at,
	}))
	require.NoError(t, m.ExchangeHistories.Insert(ctx, &models.ExchangeHistory{
		UserID: userUUID, FromCurrency: "OMR", ToCurrency: "CNY",
		Amount: decimal.RequireFromString("100"), Rate: decimal.RequireFromString("17.4"),
		Result: decimal.RequireFromString("1740"), RateDate: at, CreatedAt: at,
	}))
}

// Rows written before event sourcing, straight into each domain's tables, become their streams'
// first events, with the claims they hold; the rows themselves are left as they were, and a second
// import adds nothing.
func TestBackfillImportsRowsWrittenBeforeEventSourcing(t *testing.T) {
	ctx := context.Background()
	db := newAnt(t)

	userID, taskID, credential := uuid.NewString(), uuid.NewString(), []byte(uuid.NewString())
	name := "legacy-" + userID[:8]
	taskUUID, userUUID := uuid.MustParse(taskID), uuid.MustParse(userID)

	writeLegacyRows(t, db, userID, taskID, name, credential)

	taskBefore, err := db.Context(ctx).Tasks.Where(ant.Eq(&models.Tasks.ID, taskUUID)).First(ctx)
	require.NoError(t, err)

	importAll(t, db)

	assert.Equal(t, []string{"TaskImported"}, eventsOf(t, db, taskentity.TaskStreamID(taskID)))
	assert.Equal(t, []string{"UserImported"}, eventsOf(t, db, userentity.UserStreamID(userID)))
	assert.Equal(t, []string{"PasskeyImported"}, eventsOf(t, db, passkeyentity.PasskeyStreamID(credential)))

	assert.Equal(t, userID, claimOwner(t, db, userentity.ClaimUserEmail, name+"@test.com"))
	assert.Equal(t, userID, claimOwner(t, db, userentity.ClaimUserUsername, name))
	assert.Equal(t, userID, claimOwner(t, db, userentity.ClaimOIDCIdentity, userentity.OIDCIdentity("https://legacy.example", name)))

	history, err := db.Context(ctx).ExchangeHistories.Where(ant.Eq(&models.ExchangeHistories.UserID, userUUID)).First(ctx)
	require.NoError(t, err)
	require.NotNil(t, history.ConversionID)
	conversionID := history.ConversionID.String()
	assert.Equal(t, []string{"ConversionImported"}, eventsOf(t, db, exchangeentity.ConversionStreamID(conversionID)))

	taskAfter, err := db.Context(ctx).Tasks.Where(ant.Eq(&models.Tasks.ID, taskUUID)).First(ctx)
	require.NoError(t, err)
	assert.Equal(t, taskBefore, taskAfter, "projecting the import leaves the row as it was")

	users, err := db.Context(ctx).Users.Where(ant.Eq(&models.Users.ID, userUUID)).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), users)

	importAll(t, db)

	assert.Len(t, eventsOf(t, db, taskentity.TaskStreamID(taskID)), 1, "a second import adds nothing")
	assert.Len(t, eventsOf(t, db, exchangeentity.ConversionStreamID(conversionID)), 1)
}
