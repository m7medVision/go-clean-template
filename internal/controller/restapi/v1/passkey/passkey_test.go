package passkey_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/controller/restapi/resttest"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/passkey"
	"github.com/m7medvision/go-clean-template/internal/entity"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakePasskey answers every passkey command and query on real buses, and keeps what it was sent.
type fakePasskey struct {
	options  []byte
	token    string
	stored   passkeyentity.Passkey
	passkeys []passkeyentity.Passkey
	err      error

	// gotToken, gotName and gotBody record what FinishPasskeyRegistration was sent; gotUser and gotID
	// what RenamePasskey and DeletePasskey were sent (RenamePasskey's name goes in gotName).
	gotToken, gotName string
	gotBody           []byte
	gotUser, gotID    string
	// gotAuthTime is the auth time BeginPasskeyRegistration was sent.
	gotAuthTime time.Time
}

func (f *fakePasskey) buses() cqrs.Buses {
	b := resttest.NewBuses()
	started := func() (passkeyentity.CeremonyStarted, error) {
		return passkeyentity.CeremonyStarted{Options: f.options, Token: f.token}, f.err
	}

	cqrs.HandleQuery(b.Queries, cqrs.HandlerFunc[query.BeginPasskeyRegistration, passkeyentity.CeremonyStarted](
		func(_ context.Context, q query.BeginPasskeyRegistration) (passkeyentity.CeremonyStarted, error) {
			f.gotAuthTime = q.AuthTime

			return started()
		}))
	cqrs.HandleCommand(b.Commands, cqrs.HandlerFunc[command.FinishPasskeyRegistration, entity.Written](
		func(_ context.Context, c command.FinishPasskeyRegistration) (entity.Written, error) {
			f.gotToken, f.gotName, f.gotBody = c.Token, c.Name, c.Body

			return entity.Written{ID: f.stored.ID.String()}, f.err
		}))
	cqrs.HandleQuery(b.Queries, cqrs.HandlerFunc[query.GetPasskey, passkeyentity.Passkey](
		func(context.Context, query.GetPasskey) (passkeyentity.Passkey, error) { return f.stored, f.err }))
	cqrs.HandleQuery(b.Queries, cqrs.HandlerFunc[query.ListPasskeys, []passkeyentity.Passkey](
		func(context.Context, query.ListPasskeys) ([]passkeyentity.Passkey, error) { return f.passkeys, f.err }))
	cqrs.HandleCommand(b.Commands, cqrs.HandlerFunc[command.RenamePasskey, entity.Written](
		func(_ context.Context, c command.RenamePasskey) (entity.Written, error) {
			f.gotUser, f.gotID, f.gotName = c.UserID, c.ID, c.Name

			return entity.Written{ID: c.ID}, f.err
		}))
	cqrs.HandleCommand(b.Commands, cqrs.HandlerFunc[command.DeletePasskey, entity.Written](
		func(_ context.Context, c command.DeletePasskey) (entity.Written, error) {
			f.gotUser, f.gotID = c.UserID, c.ID

			return entity.Written{ID: c.ID}, f.err
		}))
	cqrs.HandleQuery(b.Queries, cqrs.HandlerFunc[query.BeginPasskeyLogin, passkeyentity.CeremonyStarted](
		func(context.Context, query.BeginPasskeyLogin) (passkeyentity.CeremonyStarted, error) {
			return started()
		}))
	cqrs.HandleCommand(b.Commands, cqrs.HandlerFunc[command.FinishPasskeyLogin, entity.SignedIn](
		func(_ context.Context, c command.FinishPasskeyLogin) (entity.SignedIn, error) {
			f.gotToken, f.gotBody = c.Token, c.Body

			return entity.SignedIn{Token: f.token}, f.err
		}))

	return b
}

// _ceremonyHeader carries the ceremony token on both finish endpoints.
const _ceremonyHeader = "X-Ceremony-Token"

// doCeremonyRequest is resttest.Do with the ceremony token in its header; an empty one is left out.
func doCeremonyRequest(
	ctx context.Context,
	handler http.Handler,
	target, token, ceremonyToken, body string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	if ceremonyToken != "" {
		req.Header.Set(_ceremonyHeader, ceremonyToken)
	}

	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	return resp
}

func newPasskeyRouter(t *testing.T, pk *fakePasskey) http.Handler {
	t.Helper()

	return resttest.NewRouter(pk.buses(), passkey.NewRoutes)
}

func TestPasskeyRoutesNeedAToken(t *testing.T) {
	t.Parallel()

	handler := newPasskeyRouter(t, &fakePasskey{})

	for _, tt := range []struct{ method, target string }{
		{http.MethodPost, "/v1/passkeys/register/begin"},
		{http.MethodPost, "/v1/passkeys/register/finish"},
		{http.MethodGet, "/v1/passkeys"},
		{http.MethodPatch, "/v1/passkeys/AQIDBA"},
		{http.MethodDelete, "/v1/passkeys/AQIDBA"},
	} {
		resp := resttest.Do(t.Context(), handler, tt.method, tt.target, "", "{}")
		assert.Equal(t, http.StatusUnauthorized, resp.Code, tt.target)
	}
}

func TestBeginPasskeyRegistration(t *testing.T) {
	t.Parallel()

	t.Run("returns the options as an object and the ceremony token", func(t *testing.T) {
		t.Parallel()

		handler := newPasskeyRouter(t, &fakePasskey{options: []byte(`{"challenge":"abc","rp":{"id":"localhost"}}`), token: "tok"})

		resp := resttest.Do(t.Context(), handler, http.MethodPost, "/v1/passkeys/register/begin", resttest.Token(t), "")
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		assert.JSONEq(t, `{"options":{"challenge":"abc","rp":{"id":"localhost"}},"ceremony_token":"tok"}`,
			resp.Body.String())
	})

	t.Run("passes when the caller's token was issued", func(t *testing.T) {
		t.Parallel()

		pk := &fakePasskey{}
		handler := newPasskeyRouter(t, pk)
		before := time.Now().Truncate(time.Second)

		resp := resttest.Do(t.Context(), handler, http.MethodPost, "/v1/passkeys/register/begin", resttest.Token(t), "")
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		assert.False(t, pk.gotAuthTime.Before(before), "auth time %s, before %s", pk.gotAuthTime, before)
		assert.False(t, pk.gotAuthTime.After(time.Now()), "auth time in the future: %s", pk.gotAuthTime)
	})

	// The web client asks the user to sign in again on exactly this status and detail.
	t.Run("a stale sign-in is a 401 asking to reauthenticate", func(t *testing.T) {
		t.Parallel()

		handler := newPasskeyRouter(t, &fakePasskey{err: passkeyentity.ErrPasskeyReauthRequired})

		resp := resttest.Do(t.Context(), handler, http.MethodPost, "/v1/passkeys/register/begin", resttest.Token(t), "")
		require.Equal(t, http.StatusUnauthorized, resp.Code)

		var problem struct {
			Status int    `json:"status"`
			Detail string `json:"detail"`
		}

		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &problem))
		assert.Equal(t, http.StatusUnauthorized, problem.Status)
		assert.Equal(t, "reauthentication required", problem.Detail)
	})
}

func TestFinishPasskeyRegistration(t *testing.T) {
	t.Parallel()

	const attestation = `{"id":"AQIDBA","rawId":"AQIDBA","type":"public-key","response":{"clientDataJSON":"e30"}}`

	pk := &fakePasskey{stored: passkeyentity.Passkey{
		ID: passkeyentity.PasskeyID{1, 2, 3, 4}, UserID: "user-1", Name: "Laptop",
		Credential: []byte(`{"secret":true}`), CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}}
	handler := newPasskeyRouter(t, pk)

	resp := doCeremonyRequest(t.Context(), handler,
		"/v1/passkeys/register/finish?name=Laptop", resttest.Token(t), "tok", attestation)
	require.Equal(t, http.StatusCreated, resp.Code, resp.Body.String())
	assert.JSONEq(t,
		`{"id":"AQIDBA","name":"Laptop","created_at":"2026-01-01T00:00:00Z","last_used_at":null}`,
		resp.Body.String())
	assert.Equal(t, "tok", pk.gotToken)
	assert.Equal(t, "Laptop", pk.gotName)
	assert.JSONEq(t, attestation, string(pk.gotBody))
}

func TestFinishPasskeyRegistration_Validation(t *testing.T) {
	t.Parallel()

	const attestation = `{"id":"AQIDBA","rawId":"AQIDBA","type":"public-key","response":{"clientDataJSON":"e30"}}`

	for _, tt := range []struct {
		name, target, ceremony, body string
	}{
		{"missing ceremony token is rejected", "/v1/passkeys/register/finish", "", attestation},
		{"a ceremony token in the query string is not read", "/v1/passkeys/register/finish?ceremony_token=t", "", attestation},
		{"a body that is not an object is rejected", "/v1/passkeys/register/finish", "t", `[]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := newPasskeyRouter(t, &fakePasskey{})

			resp := doCeremonyRequest(t.Context(), handler, tt.target, resttest.Token(t), tt.ceremony, tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, resp.Code, resp.Body.String())
		})
	}
}

func TestListPasskeysAnswersNoneAsAnEmptyList(t *testing.T) {
	t.Parallel()

	handler := newPasskeyRouter(t, &fakePasskey{})

	resp := resttest.Do(t.Context(), handler, http.MethodGet, "/v1/passkeys", resttest.Token(t), "")
	require.Equal(t, http.StatusOK, resp.Code)
	assert.JSONEq(t, `{"passkeys":[]}`, resp.Body.String())
}

func TestRenamePasskey(t *testing.T) {
	t.Parallel()

	t.Run("passes the caller, id and name and returns the passkey", func(t *testing.T) {
		t.Parallel()

		pk := &fakePasskey{stored: passkeyentity.Passkey{
			ID: passkeyentity.PasskeyID{1, 2, 3, 4}, UserID: "user-1", Name: "Phone",
			CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		}}
		handler := newPasskeyRouter(t, pk)

		resp := resttest.Do(t.Context(), handler, http.MethodPatch, "/v1/passkeys/AQIDBA", resttest.Token(t), `{"name":"Phone"}`)
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		assert.JSONEq(t,
			`{"id":"AQIDBA","name":"Phone","created_at":"2026-01-01T00:00:00Z","last_used_at":null}`,
			resp.Body.String())
		assert.Equal(t, "user-1", pk.gotUser)
		assert.Equal(t, "AQIDBA", pk.gotID)
		assert.Equal(t, "Phone", pk.gotName)
	})

	for _, tt := range []struct {
		name, body string
	}{
		{"an empty name is rejected", `{"name":""}`},
		{"a missing name is rejected", `{}`},
		{"a name over 64 characters is rejected", `{"name":"` + strings.Repeat("a", 65) + `"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pk := &fakePasskey{}
			handler := newPasskeyRouter(t, pk)

			resp := resttest.Do(t.Context(), handler, http.MethodPatch, "/v1/passkeys/AQIDBA", resttest.Token(t), tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, resp.Code, resp.Body.String())
			assert.Empty(t, pk.gotID, "the use case must not be called")
		})
	}
}

func TestDeletePasskeyPassesTheCallerAndIDAndAnswers204(t *testing.T) {
	t.Parallel()

	pk := &fakePasskey{}
	handler := newPasskeyRouter(t, pk)

	resp := resttest.Do(t.Context(), handler, http.MethodDelete, "/v1/passkeys/AQIDBA", resttest.Token(t), "")
	require.Equal(t, http.StatusNoContent, resp.Code, resp.Body.String())
	assert.Empty(t, resp.Body.String())
	assert.Equal(t, "user-1", pk.gotUser)
	assert.Equal(t, "AQIDBA", pk.gotID)
}

func TestBeginPasskeyLoginIsPublic(t *testing.T) {
	t.Parallel()

	handler := newPasskeyRouter(t, &fakePasskey{options: []byte(`{"challenge":"abc","rpId":"localhost"}`), token: "tok"})

	resp := resttest.Do(t.Context(), handler, http.MethodPost, "/v1/auth/passkey/begin", "", "")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	assert.JSONEq(t, `{"options":{"challenge":"abc","rpId":"localhost"},"ceremony_token":"tok"}`,
		resp.Body.String())
}

func TestFinishPasskeyLogin(t *testing.T) {
	t.Parallel()

	const assertion = `{"id":"AQIDBA","rawId":"AQIDBA","type":"public-key","response":{"clientDataJSON":"e30"}}`

	t.Run("is public, passes the token and raw assertion and returns the JWT", func(t *testing.T) {
		t.Parallel()

		pk := &fakePasskey{token: "jwt"}
		handler := newPasskeyRouter(t, pk)

		resp := doCeremonyRequest(t.Context(), handler, "/v1/auth/passkey/finish", "", "tok", assertion)
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		assert.JSONEq(t, `{"token":"jwt"}`, resp.Body.String())
		assert.Equal(t, "tok", pk.gotToken)
		assert.JSONEq(t, assertion, string(pk.gotBody))
	})

	for _, tt := range []struct{ name, target string }{
		{"missing ceremony token is rejected", "/v1/auth/passkey/finish"},
		{"a ceremony token in the query string is not read", "/v1/auth/passkey/finish?ceremony_token=t"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pk := &fakePasskey{}
			handler := newPasskeyRouter(t, pk)

			resp := doCeremonyRequest(t.Context(), handler, tt.target, "", "", assertion)
			assert.Equal(t, http.StatusUnprocessableEntity, resp.Code, resp.Body.String())
			assert.Nil(t, pk.gotBody, "the use case must not be called")
		})
	}
}
