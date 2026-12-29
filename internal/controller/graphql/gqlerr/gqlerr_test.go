package gqlerr_test

import (
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/gqlerr"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

func TestMapAnswersEachKindWithItsCodeAndMessage(t *testing.T) {
	t.Parallel()

	l := slog.New(slog.DiscardHandler)

	for _, tc := range []struct {
		err  error
		code string
		msg  string
	}{
		{taskentity.ErrInvalidTaskStatus, "BAD_USER_INPUT", "Use todo, in_progress, or done."},
		{taskentity.ErrInvalidTaskEstimate, "BAD_USER_INPUT", "Use an estimate from 0.5 to 200 hours."},
		{taskentity.ErrInvalidTaskPriority, "BAD_USER_INPUT", "Use low, medium, or high."},
		{taskentity.ErrUnknownTaskAttribute, "BAD_USER_INPUT", "Use priority, estimate, or labels."},
		{taskentity.ErrInvalidTaskLabels, "BAD_USER_INPUT", "Use at most 10 labels, each 1 to 30 characters, with no duplicates."},
		{taskentity.ErrInvalidTaskTitle, "BAD_USER_INPUT", "Use a title from 1 to 255 characters."},
		{taskentity.ErrInvalidTaskDescription, "BAD_USER_INPUT", "Use a description of at most 1000 characters."},
		{taskentity.ErrInvalidTransition, "BAD_USER_INPUT", "That task cannot move to that status."},
		{userentity.ErrInvalidUsername, "BAD_USER_INPUT", "Use a username from 3 to 255 characters."},
		{userentity.ErrInvalidEmail, "BAD_USER_INPUT", "Use an email address such as name@example.com."},
		{userentity.ErrWeakPassword, "BAD_USER_INPUT", "Use a password of at least 6 characters."},
		{userentity.ErrInvalidCredentials, "UNAUTHENTICATED", "That email or password is wrong."},
		{userentity.ErrOIDCCeremonyInvalid, "UNAUTHENTICATED", "This SSO sign-in could not be completed. Start again from the sign-in page."},
		{passkeyentity.ErrPasskeyLoginInvalid, "UNAUTHENTICATED", "This passkey sign-in could not be completed. Start again from the sign-in page."},
		{passkeyentity.ErrPasskeyCeremonyInvalid, "BAD_USER_INPUT", "This passkey could not be added. Try again."},
		{taskentity.ErrTaskForbidden, "FORBIDDEN", "You cannot access that task."},
		{entity.ErrAdminRequired, "FORBIDDEN", "You need an admin role for this."},
		{entity.ErrInvalidPage, "BAD_USER_INPUT", "Use a limit from 0 to 100 (0 means 10) and an offset of at least 0."},
		{taskentity.ErrTaskNotFound, "NOT_FOUND", "That task could not be found."},
		{userentity.ErrUserNotFound, "NOT_FOUND", "That account could not be found. Sign in again."},
		{userentity.ErrOIDCDisabled, "NOT_FOUND", "SSO sign-in is not configured. Sign in with email and password."},
		{userentity.ErrUserAlreadyExists, "CONFLICT", "An account with this email or username already exists."},
		{userentity.ErrAccountConflict, "CONFLICT", "An account with this email or username already exists. Sign in with it instead."},
		{entity.ErrConcurrencyConflict, "CONFLICT", "That record changed while this request ran. Try again."},
		{entity.ErrReadModelBehind, "UNAVAILABLE", "Saved, but not readable yet. Try again shortly."},
		{userentity.ErrOIDCUnavailable, "UNAVAILABLE", "SSO sign-in is unavailable right now. Try again later."},
		{exchangeentity.ErrInvalidConversion, "BAD_USER_INPUT", "Use two different three-letter currency codes."},
		{exchangeentity.ErrInvalidAmount, "BAD_USER_INPUT", "Use a positive amount with at most 15 digits before the point and 8 after it."},
		{exchangeentity.ErrUnsupportedCurrency, "BAD_USER_INPUT", "That currency is not supported. Try a different currency."},
		{exchangeentity.ErrRatesUnavailable, "UNAVAILABLE", "Exchange rates are unavailable right now. Try again later."},
		{entity.ErrNotImplemented, "NOT_IMPLEMENTED", "not implemented"},
		{entity.TooManyAttempts(time.Minute), "RATE_LIMITED", "Too many attempts. Try again later."},
		{errors.New("db down"), "INTERNAL", "internal server error"}, //nolint:err113 // a one-off error is the point
	} {
		var gqlErr *gqlerror.Error

		require.ErrorAs(t, gqlerr.Map(t.Context(), l, fmt.Errorf("op: %w", tc.err), "op"), &gqlErr)
		assert.Equal(t, tc.code, gqlErr.Extensions["code"], tc.err)
		assert.Equal(t, tc.msg, gqlErr.Message, tc.err)
	}
}
