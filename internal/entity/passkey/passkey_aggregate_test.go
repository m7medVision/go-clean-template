package passkey_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_owner = "user-1"
	_other = "user-2"
)

func createdAt() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }
func laterAt() time.Time   { return createdAt().Add(time.Hour) }

func passkeyID() passkeyentity.PasskeyID { return passkeyentity.PasskeyID{1, 2, 3, 4} }

func record() json.RawMessage { return json.RawMessage(`{"id":"AQIDBA"}`) }

func registered() *passkeyentity.PasskeyAggregate {
	a := &passkeyentity.PasskeyAggregate{}
	entity.Replay(a, 1, passkeyentity.PasskeyRegistered{
		PasskeyID: passkeyID(), UserID: _owner, Name: "Laptop", Credential: record(), At: createdAt(),
	})

	return a
}

func TestRegisterRecordsPasskeyRegistered(t *testing.T) {
	t.Parallel()

	a := &passkeyentity.PasskeyAggregate{}

	require.NoError(t, a.Register(passkeyID(), _owner, "Laptop", record(), createdAt()))

	assert.Equal(t, []entity.Event{passkeyentity.PasskeyRegistered{
		PasskeyID: passkeyID(), UserID: _owner, Name: "Laptop", Credential: record(), At: createdAt(),
	}}, a.Pending())
	assert.Equal(t, "passkey-AQIDBA", a.StreamID())
	require.NoError(t, a.OwnedBy(_owner))
	require.ErrorIs(t, a.OwnedBy(_other), passkeyentity.ErrPasskeyNotFound)
}

func TestRegisteringALiveCredentialAgainIsErrPasskeyExists(t *testing.T) {
	t.Parallel()

	a := registered()

	require.ErrorIs(t, a.Register(passkeyID(), _other, "Other", record(), laterAt()), passkeyentity.ErrPasskeyExists)
	assert.Empty(t, a.Pending())
}

func TestADeletedCredentialCanBeRegisteredAgain(t *testing.T) {
	t.Parallel()

	a := registered()
	require.NoError(t, a.Delete(_owner, laterAt()))
	require.False(t, a.Live())

	require.NoError(t, a.Register(passkeyID(), _owner, "Again", record(), laterAt()))
	assert.True(t, a.Live())
}

func TestRenameAndDeleteAreTheOwnersOnly(t *testing.T) {
	t.Parallel()

	a := registered()

	require.ErrorIs(t, a.Rename(_other, "x", laterAt()), passkeyentity.ErrPasskeyNotFound)
	require.ErrorIs(t, a.Delete(_other, laterAt()), passkeyentity.ErrPasskeyNotFound)
	assert.Empty(t, a.Pending())

	require.NoError(t, a.Rename(_owner, "Phone", laterAt()))
	require.NoError(t, a.Delete(_owner, laterAt()))

	assert.Equal(t, []entity.Event{
		passkeyentity.PasskeyRenamed{PasskeyID: passkeyID(), Name: "Phone", At: laterAt()},
		passkeyentity.PasskeyDeleted{PasskeyID: passkeyID(), At: laterAt()},
	}, a.Pending())
}

func TestADeletedOrMissingPasskeyIsNotFound(t *testing.T) {
	t.Parallel()

	for _, a := range []*passkeyentity.PasskeyAggregate{{}, func() *passkeyentity.PasskeyAggregate {
		d := registered()
		entity.Replay(d, 2, passkeyentity.PasskeyDeleted{PasskeyID: passkeyID(), At: laterAt()})

		return d
	}()} {
		require.ErrorIs(t, a.Rename(_owner, "x", laterAt()), passkeyentity.ErrPasskeyNotFound)
		require.ErrorIs(t, a.Delete(_owner, laterAt()), passkeyentity.ErrPasskeyNotFound)
		require.ErrorIs(t, a.Use(_owner, record(), laterAt()), passkeyentity.ErrPasskeyNotFound)
	}
}

func TestUseRecordsTheCredentialTheNextSignInVerifiesAgainst(t *testing.T) {
	t.Parallel()

	a := registered()
	updated := json.RawMessage(`{"id":"AQIDBA","signCount":2}`)

	require.ErrorIs(t, a.Use(_other, updated, laterAt()), passkeyentity.ErrPasskeyNotFound, "another user's passkey")
	require.NoError(t, a.Use(_owner, updated, laterAt()))

	assert.Equal(t, []entity.Event{passkeyentity.PasskeyUsed{PasskeyID: passkeyID(), Credential: updated, At: laterAt()}}, a.Pending())
	assert.JSONEq(t, string(updated), string(a.Credential()))
}

func TestPasskeyAggregateSnapshotKeepsTheOwnerAndTheCredential(t *testing.T) {
	t.Parallel()

	a := registered()

	data, err := json.Marshal(a.Snapshot())
	require.NoError(t, err)

	restored := &passkeyentity.PasskeyAggregate{}
	require.NoError(t, restored.RestoreSnapshot(data))
	assert.Equal(t, a.StreamID(), restored.StreamID())
	require.NoError(t, restored.OwnedBy(_owner))
	assert.JSONEq(t, string(record()), string(restored.Credential()))
}

// A snapshot stored before the aggregate kept its own state held the whole passkey; it still loads.
func TestAPasskeySnapshotOfTheFirstShapeStillLoads(t *testing.T) {
	t.Parallel()

	restored := &passkeyentity.PasskeyAggregate{}
	require.NoError(t, restored.RestoreSnapshot([]byte(`{"passkey":{"id":"AQIDBA","name":"Laptop",
		"created_at":"2026-01-01T09:00:00Z","last_used_at":null},"user_id":"user-1","credential":{"id":"AQIDBA"},
		"registered":true,"deleted":false}`)))

	assert.Equal(t, "passkey-AQIDBA", restored.StreamID())
	require.NoError(t, restored.OwnedBy(_owner))
	assert.JSONEq(t, string(record()), string(restored.Credential()))
}

func TestAPasskeysNameIsTrimmedDefaultedAndBounded(t *testing.T) {
	t.Parallel()

	a := &passkeyentity.PasskeyAggregate{}
	require.NoError(t, a.Register(passkeyID(), _owner, "  Laptop ", record(), createdAt()))
	require.NoError(t, a.Rename(_owner, "   ", laterAt()))
	require.ErrorIs(t, a.Rename(_owner, strings.Repeat("a", passkeyentity.MaxPasskeyNameLen+1), laterAt()),
		passkeyentity.ErrInvalidPasskeyName)

	assert.Equal(t, []entity.Event{
		passkeyentity.PasskeyRegistered{PasskeyID: passkeyID(), UserID: _owner, Name: "Laptop", Credential: record(), At: createdAt()},
		passkeyentity.PasskeyRenamed{PasskeyID: passkeyID(), Name: "Passkey", At: laterAt()},
	}, a.Pending())
}
