package apierr_test

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/apierr"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProblemAnswersEachKindWithItsStatusAndMessage(t *testing.T) {
	t.Parallel()

	l := slog.New(slog.DiscardHandler)

	for _, tc := range []struct {
		err    error
		status int
		detail string
	}{
		{taskentity.ErrInvalidTaskStatus, http.StatusBadRequest, "Use todo, in_progress, or done."},
		{taskentity.ErrInvalidTaskEstimate, http.StatusBadRequest, "Use an estimate from 0.5 to 200 hours."},
		{taskentity.ErrInvalidTaskPriority, http.StatusBadRequest, "Use low, medium, or high."},
		{taskentity.ErrUnknownTaskAttribute, http.StatusBadRequest, "Use priority, estimate, or labels."},
		{taskentity.ErrInvalidTaskLabels, http.StatusBadRequest, "Use at most 10 labels, each 1 to 30 characters, with no duplicates."},
		{taskentity.ErrInvalidTaskTitle, http.StatusBadRequest, "Use a title from 1 to 255 characters."},
		{taskentity.ErrInvalidTaskDescription, http.StatusBadRequest, "Use a description of at most 1000 characters."},
		{taskentity.ErrInvalidTransition, http.StatusBadRequest, "That task cannot move to that status."},
		{userentity.ErrInvalidUsername, http.StatusBadRequest, "Use a username from 3 to 255 characters."},
		{userentity.ErrInvalidEmail, http.StatusBadRequest, "Use an email address such as name@example.com."},
		{userentity.ErrWeakPassword, http.StatusBadRequest, "Use a password of at least 6 characters."},
		{userentity.ErrInvalidCredentials, http.StatusUnauthorized, "That email or password is wrong."},
		{userentity.ErrOIDCCeremonyInvalid, http.StatusUnauthorized, "This SSO sign-in could not be completed. Start again from the sign-in page."},
		{passkeyentity.ErrPasskeyLoginInvalid, http.StatusUnauthorized, "This passkey sign-in could not be completed. Start again from the sign-in page."},
		{passkeyentity.ErrPasskeyCeremonyInvalid, http.StatusBadRequest, "This passkey could not be added. Try again."},
		{taskentity.ErrTaskForbidden, http.StatusForbidden, "You cannot access that task."},
		{entity.ErrAdminRequired, http.StatusForbidden, "You need an admin role for this."},
		{entity.ErrInvalidPage, http.StatusBadRequest, "Use a limit from 0 to 100 (0 means 10) and an offset of at least 0."},
		{taskentity.ErrTaskNotFound, http.StatusNotFound, "That task could not be found."},
		{passkeyentity.ErrPasskeyNotFound, http.StatusNotFound, "That passkey could not be found."},
		{userentity.ErrUserNotFound, http.StatusNotFound, "That account could not be found. Sign in again."},
		{userentity.ErrOIDCDisabled, http.StatusNotFound, "SSO sign-in is not configured. Sign in with email and password."},
		{userentity.ErrUserAlreadyExists, http.StatusConflict, "An account with this email or username already exists."},
		{userentity.ErrAccountConflict, http.StatusConflict, "An account with this email or username already exists. Sign in with it instead."},
		{entity.ErrConcurrencyConflict, http.StatusConflict, "That record changed while this request ran. Try again."},
		{entity.ErrReadModelBehind, http.StatusServiceUnavailable, "Saved, but not readable yet. Try again shortly."},
		{userentity.ErrOIDCUnavailable, http.StatusBadGateway, "SSO sign-in is unavailable right now. Try again later."},
		{exchangeentity.ErrInvalidConversion, http.StatusBadRequest, "Use two different three-letter currency codes."},
		{exchangeentity.ErrInvalidAmount, http.StatusBadRequest, "Use a positive amount with at most 15 digits before the point and 8 after it."},
		{exchangeentity.ErrUnsupportedCurrency, http.StatusBadRequest, "That currency is not supported. Try a different currency."},
		{exchangeentity.ErrRatesUnavailable, http.StatusBadGateway, "Exchange rates are unavailable right now. Try again later."},
		{entity.ErrNotImplemented, http.StatusNotImplemented, "not implemented"},
		{entity.ErrTooManyAttempts, http.StatusTooManyRequests, "Too many attempts. Try again later."},
		{errors.New("db down"), http.StatusInternalServerError, "internal server error"}, //nolint:err113 // a one-off error is the point
	} {
		var se huma.StatusError

		require.ErrorAs(t, apierr.Problem(t.Context(), l, fmt.Errorf("op: %w", tc.err), "op"), &se)
		assert.Equal(t, tc.status, se.GetStatus(), tc.err)

		var model *huma.ErrorModel

		require.ErrorAs(t, se, &model)
		assert.Equal(t, tc.detail, model.Detail, tc.err)
	}
}

func TestProblemTellsARateLimitedCallerWhenToRetry(t *testing.T) {
	t.Parallel()

	l := slog.New(slog.DiscardHandler)

	for _, tc := range []struct {
		name       string
		err        error
		retryAfter []string
	}{
		{"a wait in whole seconds", entity.TooManyAttempts(3 * time.Second), []string{"3"}},
		{"a part second rounded up", entity.TooManyAttempts(1500 * time.Millisecond), []string{"2"}},
		{"never below one second", entity.TooManyAttempts(100 * time.Millisecond), []string{"1"}},
		{"a wait already over", entity.TooManyAttempts(0), []string{"1"}},
		{"no header without a wait", entity.ErrTooManyAttempts, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			problem := apierr.Problem(t.Context(), l, fmt.Errorf("op: %w", tc.err), "op")

			var se huma.StatusError

			require.ErrorAs(t, problem, &se)
			assert.Equal(t, http.StatusTooManyRequests, se.GetStatus())

			he, ok := errors.AsType[huma.HeadersError](problem)
			if tc.retryAfter == nil {
				assert.False(t, ok)

				return
			}

			require.True(t, ok)
			assert.Equal(t, http.Header{"Retry-After": tc.retryAfter}, he.GetHeaders())
		})
	}
}

func TestCommandErrorsAddWhatAnyCommandCanAnswer(t *testing.T) {
	t.Parallel()

	assert.Equal(t,
		[]int{http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict, http.StatusInternalServerError, http.StatusServiceUnavailable},
		apierr.CommandErrors(http.StatusNotFound, http.StatusUnauthorized, http.StatusConflict))
	assert.Equal(t, []int{http.StatusUnauthorized, http.StatusInternalServerError}, apierr.QueryErrors(http.StatusUnauthorized))
}
