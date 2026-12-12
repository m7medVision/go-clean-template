package mail_test

import (
	"testing"

	mailentity "github.com/m7medvision/go-clean-template/internal/entity/mail"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeEmail_RoundTrips(t *testing.T) {
	t.Parallel()

	sent := mailentity.WelcomeEmail{To: "john@example.com", Username: "johndoe", LoginURL: "https://example.com/login"}

	body, err := mailentity.EncodeEmail(sent)
	require.NoError(t, err)

	got, err := mailentity.DecodeEmail(body)
	require.NoError(t, err)

	assert.Equal(t, sent, got)
	assert.Equal(t, "john@example.com", got.Recipient())
}
