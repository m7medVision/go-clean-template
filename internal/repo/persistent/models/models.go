// Package models declares the database as ant models: one struct per table, a probe per model and
// the context that holds them. Migrations generate the schema from these structs, so a column,
// key, index or default lives here and nowhere else.
package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/shopspring/decimal"
	"github.com/skudra-go/ant"
)

const (
	// _taskStatusLength is the width of tasks.status.
	_taskStatusLength = 20
	// _currencyLength is the width of the exchange's currency columns.
	_currencyLength = 3
)

// BackfillMarker records that a domain's pre-event-sourcing rows were imported.
type BackfillMarker struct {
	Domain     string
	ImportedAt time.Time
}

// BackfillMarkers names the columns of BackfillMarker.
var BackfillMarkers = ant.Fields[BackfillMarker]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (BackfillMarker) Configure(b *ant.ModelBuilder[BackfillMarker]) {
	b.Key(&BackfillMarkers.Domain)
	b.Column(&BackfillMarkers.ImportedAt).Default("now()")
}

// Claim is a value reserved for an owner within a scope.
type Claim struct {
	Scope   string
	Value   string
	OwnerID string
}

// Claims names the columns of Claim.
var Claims = ant.Fields[Claim]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (Claim) Configure(b *ant.ModelBuilder[Claim]) {
	b.CompositeKey(ant.F(&Claims.Scope), ant.F(&Claims.Value))
}

// Event is one appended event. Position orders the whole store.
type Event struct {
	Position      int64
	StreamID      string
	StreamVersion int32
	Type          string
	SchemaVersion int32
	Payload       json.RawMessage
	Metadata      json.RawMessage
	RecordedAt    time.Time
}

// Events names the columns of Event.
var Events = ant.Fields[Event]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (Event) Configure(b *ant.ModelBuilder[Event]) {
	b.Key(&Events.Position)
	b.Column(&Events.Payload).NotNull()
	b.Column(&Events.Metadata).NotNull().Default("'{}'")
	b.Column(&Events.RecordedAt).Default("now()")
	b.Index(&Events.StreamID).And(&Events.StreamVersion).Unique().Name("events_stream_id_stream_version_key")
}

// ExchangeHistory is one conversion a user made.
type ExchangeHistory struct {
	ID           int64
	ConversionID *uuid.UUID
	UserID       uuid.UUID
	FromCurrency string
	ToCurrency   string
	Amount       decimal.Decimal
	Rate         decimal.Decimal
	Result       decimal.Decimal
	RateDate     time.Time
	CreatedAt    time.Time
}

// ExchangeHistories names the columns of ExchangeHistory.
var ExchangeHistories = ant.Fields[ExchangeHistory]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (ExchangeHistory) Configure(b *ant.ModelBuilder[ExchangeHistory]) {
	b.Table("exchange_history")
	b.NoTimestamps()
	b.Column(&ExchangeHistories.FromCurrency).Fixed(_currencyLength)
	b.Column(&ExchangeHistories.ToCurrency).Fixed(_currencyLength)
	b.Column(&ExchangeHistories.RateDate).Type("date")
	b.Column(&ExchangeHistories.CreatedAt).Default("now()")
	b.Index(&ExchangeHistories.ConversionID).Unique().Name("exchange_history_conversion_id_key")
	b.Index(&ExchangeHistories.UserID).And(&ExchangeHistories.CreatedAt).Name("idx_exchange_history_user_id")
}

// ProjectionCheckpoint is how far a subscriber has read the store.
type ProjectionCheckpoint struct {
	Name      string
	Position  int64
	UpdatedAt time.Time
}

// ProjectionCheckpoints names the columns of ProjectionCheckpoint.
var ProjectionCheckpoints = ant.Fields[ProjectionCheckpoint]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (ProjectionCheckpoint) Configure(b *ant.ModelBuilder[ProjectionCheckpoint]) {
	b.Key(&ProjectionCheckpoints.Name)
	b.NoTimestamps()
	b.Column(&ProjectionCheckpoints.Position).Default("0")
	b.Column(&ProjectionCheckpoints.UpdatedAt).Default("now()")
}

// Snapshot is a stream's state at a version, so a load replays from there.
type Snapshot struct {
	StreamID      string
	StreamVersion int32
	SchemaVersion int32
	Payload       json.RawMessage
	TakenAt       time.Time
}

// Snapshots names the columns of Snapshot.
var Snapshots = ant.Fields[Snapshot]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (Snapshot) Configure(b *ant.ModelBuilder[Snapshot]) {
	b.Key(&Snapshots.StreamID)
	b.Column(&Snapshots.Payload).NotNull()
	b.Column(&Snapshots.TakenAt).Default("now()")
}

// Task is a user's task.
type Task struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Title       string
	Description *string
	Status      taskentity.TaskStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Tasks names the columns of Task.
var Tasks = ant.Fields[Task]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (Task) Configure(b *ant.ModelBuilder[Task]) {
	b.NoTimestamps()
	b.Column(&Tasks.Description).Default("''")
	b.Column(&Tasks.Status).Length(_taskStatusLength).Default("'todo'")
	b.Column(&Tasks.CreatedAt).Default("now()")
	b.Column(&Tasks.UpdatedAt).Default("now()")
	b.Index(&Tasks.UserID).Name("idx_tasks_user_id")
	b.Index(&Tasks.UserID).And(&Tasks.Status).Name("idx_tasks_user_status")
}

// User is an account.
type User struct {
	ID           uuid.UUID
	Username     string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Users names the columns of User.
var Users = ant.Fields[User]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (User) Configure(b *ant.ModelBuilder[User]) {
	b.NoTimestamps()
	b.Column(&Users.CreatedAt).Default("now()")
	b.Column(&Users.UpdatedAt).Default("now()")
	b.Index(&Users.Email).Name("idx_users_email")
}

// UserIdentity is an account's identity at an issuer.
type UserIdentity struct {
	Issuer    string
	Subject   string
	UserID    uuid.UUID
	CreatedAt time.Time
}

// UserIdentities names the columns of UserIdentity.
var UserIdentities = ant.Fields[UserIdentity]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (UserIdentity) Configure(b *ant.ModelBuilder[UserIdentity]) {
	b.CompositeKey(ant.F(&UserIdentities.Issuer), ant.F(&UserIdentities.Subject))
	b.NoTimestamps()
	b.Column(&UserIdentities.CreatedAt).Default("now()")
	b.Index(&UserIdentities.UserID).Name("idx_user_identities_user_id")
}

// WebauthnCredential is a passkey registered for an account.
type WebauthnCredential struct {
	ID         passkeyentity.PasskeyID
	UserID     uuid.UUID
	Name       string
	Credential json.RawMessage
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// WebauthnCredentials names the columns of WebauthnCredential.
var WebauthnCredentials = ant.Fields[WebauthnCredential]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (WebauthnCredential) Configure(b *ant.ModelBuilder[WebauthnCredential]) {
	b.Key(&WebauthnCredentials.ID)
	b.NoTimestamps()
	b.Column(&WebauthnCredentials.ID).NotNull()
	b.Column(&WebauthnCredentials.Credential).NotNull()
	b.Column(&WebauthnCredentials.CreatedAt).Default("now()")
	b.Index(&WebauthnCredentials.UserID).Name("idx_webauthn_credentials_user_id")
}

// WebauthnUsedChallenge is a challenge hash that cannot be used again.
type WebauthnUsedChallenge struct {
	ChallengeHash []byte
	ExpiresAt     time.Time
}

// WebauthnUsedChallenges names the columns of WebauthnUsedChallenge.
var WebauthnUsedChallenges = ant.Fields[WebauthnUsedChallenge]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (WebauthnUsedChallenge) Configure(b *ant.ModelBuilder[WebauthnUsedChallenge]) {
	b.Key(&WebauthnUsedChallenges.ChallengeHash)
	b.Column(&WebauthnUsedChallenges.ChallengeHash).NotNull()
	b.Index(&WebauthnUsedChallenges.ExpiresAt).Name("idx_webauthn_used_challenges_expires_at")
}

// EventStoreLock serializes appends: every append locks its single row until its transaction ends,
// so positions commit in the order they are assigned.
type EventStoreLock struct {
	ID int32
}

// EventStoreLocks names the columns of EventStoreLock.
var EventStoreLocks = ant.Fields[EventStoreLock]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table: the row's ID is the application's, not the database's.
func (EventStoreLock) Configure(b *ant.ModelBuilder[EventStoreLock]) {
	b.Key(&EventStoreLocks.ID).NotGenerated()
}

// Outbox holds one wake-up per committed append. The row is written in the append's transaction, so
// it exists exactly when the events do; a relay publishes it and deletes it.
type Outbox struct {
	ID        int64
	CreatedAt time.Time
}

// Outboxes names the columns of Outbox.
var Outboxes = ant.Fields[Outbox]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (Outbox) Configure(b *ant.ModelBuilder[Outbox]) {
	b.Key(&Outboxes.ID)
	b.Column(&Outboxes.CreatedAt).Default("now()")
}

// SubscriberLock is the row a runner locks for the transaction that handles one subscriber. The
// worker creates one row per subscriber. A missing row is a setup error; a row another transaction
// holds means that runner is busy.
type SubscriberLock struct {
	Name string
}

// SubscriberLocks names the columns of SubscriberLock.
var SubscriberLocks = ant.Fields[SubscriberLock]() //nolint:gochecknoglobals // ant identifies a column by the address of a probe's field, so a probe lives at package level.

// Configure declares the table as the baseline does.
func (SubscriberLock) Configure(b *ant.ModelBuilder[SubscriberLock]) {
	b.Key(&SubscriberLocks.Name)
}

// AppDB is the application's database: one table per model.
type AppDB struct {
	ant.Context

	BackfillMarkers        ant.Table[BackfillMarker]
	Claims                 ant.Table[Claim]
	Events                 ant.Table[Event]
	EventStoreLocks        ant.Table[EventStoreLock]
	ExchangeHistories      ant.Table[ExchangeHistory]
	Outboxes               ant.Table[Outbox]
	ProjectionCheckpoints  ant.Table[ProjectionCheckpoint]
	Snapshots              ant.Table[Snapshot]
	SubscriberLocks        ant.Table[SubscriberLock]
	Tasks                  ant.Table[Task]
	UserIdentities         ant.Table[UserIdentity]
	Users                  ant.Table[User]
	WebauthnCredentials    ant.Table[WebauthnCredential]
	WebauthnUsedChallenges ant.Table[WebauthnUsedChallenge]
}
