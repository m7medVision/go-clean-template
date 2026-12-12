package entity_test

import (
	"strings"
	"testing"

	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/stretchr/testify/require"
)

// A record is its owner's to read. To anyone else a task is forbidden, and a passkey or a conversion
// does not exist.
func TestOnlyTheOwnerReadsARecord(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		readableBy func(userID string) error
		other      error
	}{
		"task":       {(&taskentity.Task{UserID: _owner}).ReadableBy, taskentity.ErrTaskForbidden},
		"passkey":    {(&passkeyentity.Passkey{UserID: _owner}).ReadableBy, passkeyentity.ErrPasskeyNotFound},
		"conversion": {(&exchangeentity.Conversion{UserID: _owner}).ReadableBy, exchangeentity.ErrConversionNotFound},
	} {
		require.NoError(t, tc.readableBy(_owner), name)
		require.ErrorIs(t, tc.readableBy(_other), tc.other, name)
	}
}

func TestTaskTextLimits(t *testing.T) {
	t.Parallel()

	for _, ok := range [][2]string{
		{"a", ""},
		{strings.Repeat("é", taskentity.MaxTaskTitleLen), strings.Repeat("é", taskentity.MaxTaskDescriptionLen)},
	} {
		require.NoError(t, taskentity.ValidateTaskText(ok[0], ok[1]))
	}

	require.ErrorIs(t, taskentity.ValidateTaskText("", ""), taskentity.ErrInvalidTaskTitle)
	require.ErrorIs(t, taskentity.ValidateTaskText(strings.Repeat("a", taskentity.MaxTaskTitleLen+1), ""), taskentity.ErrInvalidTaskTitle)
	require.ErrorIs(t, taskentity.ValidateTaskText("a", strings.Repeat("a", taskentity.MaxTaskDescriptionLen+1)),
		taskentity.ErrInvalidTaskDescription)
}

func TestTaskStatusMustBeKnown(t *testing.T) {
	t.Parallel()

	require.NoError(t, taskentity.ValidateTaskStatus(taskentity.TaskStatusDone))
	require.ErrorIs(t, taskentity.ValidateTaskStatus("archived"), taskentity.ErrInvalidTaskStatus)
}

// A list's status filter is optional on every transport: an empty one means any status, and any
// other is passed on for the query to validate.
func TestAnEmptyStatusFilterMeansAny(t *testing.T) {
	t.Parallel()

	require.Nil(t, taskentity.TaskStatusFilter(""))

	filter := taskentity.TaskStatusFilter(taskentity.TaskStatusDone)
	require.NotNil(t, filter)
	require.Equal(t, taskentity.TaskStatusDone, *filter)

	filter = taskentity.TaskStatusFilter("archived")
	require.NotNil(t, filter)
	require.Equal(t, taskentity.TaskStatus("archived"), *filter)
}

func TestSignUpRules(t *testing.T) {
	t.Parallel()

	require.NoError(t, userentity.ValidateSignUp("bob", "bob@example.com", "secret"))

	for name, tc := range map[string]struct {
		username, email, password string
		want                      error
	}{
		"short username":    {"bo", "bob@example.com", "secret", userentity.ErrInvalidUsername},
		"long username":     {strings.Repeat("b", userentity.MaxUsernameLen+1), "bob@example.com", "secret", userentity.ErrInvalidUsername},
		"no email":          {"bob", "", "secret", userentity.ErrInvalidEmail},
		"email with a name": {"bob", "Bob <bob@example.com>", "secret", userentity.ErrInvalidEmail},
		"not an email":      {"bob", "bob", "secret", userentity.ErrInvalidEmail},
		"short password":    {"bob", "bob@example.com", "12345", userentity.ErrWeakPassword},
		"empty password":    {"bob", "bob@example.com", "", userentity.ErrWeakPassword},
	} {
		require.ErrorIs(t, userentity.ValidateSignUp(tc.username, tc.email, tc.password), tc.want, name)
	}
}
