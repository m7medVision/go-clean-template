package passkey_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/passkey"
	"github.com/stretchr/testify/require"
)

func at() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }

func id() entity.PasskeyID { return entity.PasskeyID{1, 2, 3, 4} }

func credential() json.RawMessage { return json.RawMessage(`{"id":"AQIDBA"}`) }

func TestThePasskeyProjectorHasACaseForEveryEventItHandles(t *testing.T) {
	t.Parallel()

	for _, e := range passkey.NewProjector(nil).Handles() {
		require.NotErrorIs(t, passkey.ApplyPasskey(e), entity.ErrUnhandledEvent, e.EventType())
	}

	require.ErrorIs(t, passkey.ApplyPasskey(entity.TaskDeleted{}), entity.ErrUnhandledEvent)
}
