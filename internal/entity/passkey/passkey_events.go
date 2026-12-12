package passkey

import (
	"encoding/json"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
)

// PasskeyRegistered is a WebAuthn credential a user registered.
type PasskeyRegistered struct {
	PasskeyID  PasskeyID       `json:"passkey_id"`
	UserID     string          `json:"user_id"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
	At         time.Time       `json:"at"`
}

// PasskeyRenamed gives a passkey a new name.
type PasskeyRenamed struct {
	PasskeyID PasskeyID `json:"passkey_id"`
	Name      string    `json:"name"`
	At        time.Time `json:"at"`
}

// PasskeyUsed is a sign-in with a passkey: the credential record as the login left it (its new sign
// count), and when.
type PasskeyUsed struct {
	PasskeyID  PasskeyID       `json:"passkey_id"`
	Credential json.RawMessage `json:"credential"`
	At         time.Time       `json:"at"`
}

// PasskeyDeleted removes a passkey: it can no longer sign in.
type PasskeyDeleted struct {
	PasskeyID PasskeyID `json:"passkey_id"`
	At        time.Time `json:"at"`
}

// PasskeyImported is a passkey stored before passkeys stored events: the backfill's one event per
// webauthn_credentials row.
type PasskeyImported struct {
	PasskeyID  PasskeyID       `json:"passkey_id"`
	UserID     string          `json:"user_id"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
	CreatedAt  time.Time       `json:"created_at"`
	LastUsedAt *time.Time      `json:"last_used_at"`
}

func (PasskeyRegistered) EventType() string { return "PasskeyRegistered" }

// SchemaVersion is the version of the event's shape, raised with an upcast when it changes.
func (PasskeyRegistered) SchemaVersion() int { return 1 }

func (PasskeyRenamed) EventType() string { return "PasskeyRenamed" }

func (PasskeyRenamed) SchemaVersion() int { return 1 }

func (PasskeyUsed) EventType() string { return "PasskeyUsed" }

func (PasskeyUsed) SchemaVersion() int { return 1 }

func (PasskeyDeleted) EventType() string { return "PasskeyDeleted" }

func (PasskeyDeleted) SchemaVersion() int { return 1 }

func (PasskeyImported) EventType() string { return "PasskeyImported" }

func (PasskeyImported) SchemaVersion() int { return 1 }

// PasskeyEvents lists the passkey events, one zero value each.
func PasskeyEvents() []entity.Event {
	return []entity.Event{PasskeyRegistered{}, PasskeyRenamed{}, PasskeyUsed{}, PasskeyDeleted{}, PasskeyImported{}}
}
