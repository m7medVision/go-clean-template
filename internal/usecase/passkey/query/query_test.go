package query_test

import (
	"context"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/google/uuid"
	"github.com/m7medvision/go-clean-template/config"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/ceremony"
	"github.com/m7medvision/go-clean-template/internal/repo/ceremony/ceremonytest"
	"github.com/m7medvision/go-clean-template/internal/repo/repomock"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func newCeremony(t *testing.T) *ceremony.Ceremony {
	t.Helper()

	c, err := ceremony.New(ceremonytest.SigningKey, config.WebAuthn{
		RPID: ceremonytest.RPID, RPName: ceremonytest.RPName, RPOrigins: []string{ceremonytest.RPOrigin},
		CeremonyTimeout: ceremonytest.CeremonyTimeout, ReauthMaxAge: ceremonytest.ReauthMaxAge,
	}, time.Now)
	require.NoError(t, err)

	return c
}

type reads struct {
	users    *repomock.MockUserReadModel
	passkeys *repomock.MockPasskeyReadModel
}

func newReads(t *testing.T) reads {
	t.Helper()

	ctrl := gomock.NewController(t)

	return reads{users: repomock.NewMockUserReadModel(ctrl), passkeys: repomock.NewMockPasskeyReadModel(ctrl)}
}

func newUser() userentity.User {
	return userentity.User{ID: uuid.NewString(), Username: "alice", Email: "alice@example.com"}
}

func TestBeginPasskeyRegistrationStartsACeremonyTheBrowserCanAnswer(t *testing.T) {
	t.Parallel()

	r := newReads(t)
	user := newUser()
	r.users.EXPECT().ByID(gomock.Any(), user.ID).Return(user, nil)
	r.passkeys.EXPECT().ListByUser(gomock.Any(), user.ID).Return(nil, nil)

	h := query.BeginPasskeyRegistrationHandler{Ceremony: newCeremony(t), Users: r.users, Passkeys: r.passkeys}

	started, err := h.Handle(context.Background(), query.BeginPasskeyRegistration{UserID: user.ID, AuthTime: time.Now()})
	require.NoError(t, err)
	require.NotEmpty(t, started.Token)

	parsed, err := virtualwebauthn.ParseAttestationOptions(string(started.Options))
	require.NoError(t, err)
	assert.Equal(t, user.Email, parsed.UserName)
}

func TestBeginPasskeyRegistrationRefusesAStaleSignInBeforeReadingAnything(t *testing.T) {
	t.Parallel()

	r := newReads(t)
	h := query.BeginPasskeyRegistrationHandler{Ceremony: newCeremony(t), Users: r.users, Passkeys: r.passkeys}

	_, err := h.Handle(context.Background(), query.BeginPasskeyRegistration{
		UserID: uuid.NewString(), AuthTime: time.Now().Add(-ceremonytest.ReauthMaxAge - time.Minute),
	})

	require.ErrorIs(t, err, passkeyentity.ErrPasskeyReauthRequired)
}

func TestBeginPasskeyLoginStartsADiscoverableCeremony(t *testing.T) {
	t.Parallel()

	started, err := query.BeginPasskeyLoginHandler{Ceremony: newCeremony(t)}.Handle(context.Background(), query.BeginPasskeyLogin{})
	require.NoError(t, err)
	require.NotEmpty(t, started.Token)

	parsed, err := virtualwebauthn.ParseAssertionOptions(string(started.Options))
	require.NoError(t, err)
	assert.Empty(t, parsed.AllowCredentials)
}

func TestGetPasskeyReadsOneOfTheUsersPasskeys(t *testing.T) {
	t.Parallel()

	r := newReads(t)
	want := passkeyentity.Passkey{ID: passkeyentity.PasskeyID{1, 2, 3, 4}, UserID: "u1", Name: "Laptop"}
	r.passkeys.EXPECT().Get(gomock.Any(), passkeyentity.PasskeyID{1, 2, 3, 4}).Return(want, nil).Times(2)
	h := query.GetPasskeyHandler{Passkeys: r.passkeys}

	got, err := h.Handle(context.Background(), query.GetPasskey{UserID: "u1", ID: "AQIDBA"})
	require.NoError(t, err)
	assert.Equal(t, want, got)

	_, err = h.Handle(context.Background(), query.GetPasskey{UserID: "u2", ID: "AQIDBA"})
	require.ErrorIs(t, err, passkeyentity.ErrPasskeyNotFound, "another user's passkey, as one that does not exist")
}

func TestGetPasskeyOfAnIDThatIsNotBase64URLIsNotFound(t *testing.T) {
	t.Parallel()

	_, err := query.GetPasskeyHandler{Passkeys: newReads(t).passkeys}.Handle(context.Background(),
		query.GetPasskey{UserID: "u1", ID: "not base64!"})

	require.ErrorIs(t, err, passkeyentity.ErrPasskeyNotFound)
}
