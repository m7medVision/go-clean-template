package rpcerr_test

import (
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/rpcerr"
	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestStatusAnswersEachKindWithItsCodeAndMessage(t *testing.T) {
	t.Parallel()

	l := slog.New(slog.DiscardHandler)

	for _, tc := range []struct {
		err  error
		code codes.Code
		msg  string
	}{
		{taskentity.ErrInvalidTaskStatus, codes.InvalidArgument, "Use todo, in_progress, or done."},
		{taskentity.ErrInvalidTaskEstimate, codes.InvalidArgument, "Use an estimate from 0.5 to 200 hours."},
		{taskentity.ErrInvalidTaskPriority, codes.InvalidArgument, "Use low, medium, or high."},
		{taskentity.ErrUnknownTaskAttribute, codes.InvalidArgument, "Use priority, estimate, or labels."},
		{taskentity.ErrInvalidTaskLabels, codes.InvalidArgument, "Use at most 10 labels, each 1 to 30 characters, with no duplicates."},
		{taskentity.ErrInvalidTaskTitle, codes.InvalidArgument, "Use a title from 1 to 255 characters."},
		{taskentity.ErrInvalidTaskDescription, codes.InvalidArgument, "Use a description of at most 1000 characters."},
		{taskentity.ErrInvalidTransition, codes.InvalidArgument, "That task cannot move to that status."},
		{userentity.ErrInvalidUsername, codes.InvalidArgument, "Use a username from 3 to 255 characters."},
		{userentity.ErrInvalidEmail, codes.InvalidArgument, "Use an email address such as name@example.com."},
		{userentity.ErrWeakPassword, codes.InvalidArgument, "Use a password of at least 6 characters."},
		{userentity.ErrInvalidCredentials, codes.Unauthenticated, "That email or password is wrong."},
		{userentity.ErrOIDCCeremonyInvalid, codes.Unauthenticated, "This SSO sign-in could not be completed. Start again from the sign-in page."},
		{passkeyentity.ErrPasskeyLoginInvalid, codes.Unauthenticated, "This passkey sign-in could not be completed. Start again from the sign-in page."},
		{passkeyentity.ErrPasskeyCeremonyInvalid, codes.InvalidArgument, "This passkey could not be added. Try again."},
		{taskentity.ErrTaskForbidden, codes.PermissionDenied, "You cannot access that task."},
		{entity.ErrAdminRequired, codes.PermissionDenied, "You need an admin role for this."},
		{entity.ErrInvalidPage, codes.InvalidArgument, "Use a limit from 0 to 100 (0 means 10) and an offset of at least 0."},
		{taskentity.ErrTaskNotFound, codes.NotFound, "That task could not be found."},
		{userentity.ErrUserNotFound, codes.NotFound, "That account could not be found. Sign in again."},
		{userentity.ErrOIDCDisabled, codes.NotFound, "SSO sign-in is not configured. Sign in with email and password."},
		{userentity.ErrUserAlreadyExists, codes.AlreadyExists, "An account with this email or username already exists."},
		{userentity.ErrAccountConflict, codes.AlreadyExists, "An account with this email or username already exists. Sign in with it instead."},
		{entity.ErrConcurrencyConflict, codes.Aborted, "That record changed while this request ran. Try again."},
		{entity.ErrReadModelBehind, codes.Unavailable, "Saved, but not readable yet. Try again shortly."},
		{userentity.ErrOIDCUnavailable, codes.Unavailable, "SSO sign-in is unavailable right now. Try again later."},
		{exchangeentity.ErrInvalidConversion, codes.InvalidArgument, "Use two different three-letter currency codes."},
		{exchangeentity.ErrInvalidAmount, codes.InvalidArgument, "Use a positive amount with at most 15 digits before the point and 8 after it."},
		{exchangeentity.ErrUnsupportedCurrency, codes.InvalidArgument, "That currency is not supported. Try a different currency."},
		{exchangeentity.ErrRatesUnavailable, codes.Unavailable, "Exchange rates are unavailable right now. Try again later."},
		{entity.ErrNotImplemented, codes.Unimplemented, "not implemented"},
		{entity.ErrTooManyAttempts, codes.ResourceExhausted, "Too many attempts. Try again later."},
		{errors.New("db down"), codes.Internal, "internal server error"}, //nolint:err113 // a one-off error is the point
	} {
		st, ok := status.FromError(rpcerr.Status(t.Context(), l, fmt.Errorf("op: %w", tc.err), "op"))
		assert.True(t, ok, tc.err)
		assert.Equal(t, tc.code, st.Code(), tc.err)
		assert.Equal(t, tc.msg, st.Message(), tc.err)
	}
}

func TestStatusTellsARateLimitedCallerWhenToRetry(t *testing.T) {
	t.Parallel()

	l := slog.New(slog.DiscardHandler)

	for _, tc := range []struct {
		name    string
		err     error
		details []time.Duration
	}{
		{"the wait as retry info", entity.TooManyAttempts(1500 * time.Millisecond), []time.Duration{1500 * time.Millisecond}},
		{"no retry info without a wait", entity.ErrTooManyAttempts, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			st, ok := status.FromError(rpcerr.Status(t.Context(), l, fmt.Errorf("op: %w", tc.err), "op"))
			require.True(t, ok)
			assert.Equal(t, codes.ResourceExhausted, st.Code())

			var delays []time.Duration

			for _, detail := range st.Details() {
				info, isRetry := detail.(*errdetails.RetryInfo)
				require.True(t, isRetry, detail)

				delays = append(delays, info.GetRetryDelay().AsDuration())
			}

			assert.Equal(t, tc.details, delays)
		})
	}
}
