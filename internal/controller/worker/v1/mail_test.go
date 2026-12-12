package v1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	v1 "github.com/m7medvision/go-clean-template/internal/controller/worker/v1"
	mailentity "github.com/m7medvision/go-clean-template/internal/entity/mail"
	"github.com/m7medvision/go-clean-template/internal/usecase/mail/command"
	"github.com/m7medvision/go-clean-template/pkg/broker"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeMail answers DeliverEmail on a real command bus: it records what it delivers and fails with
// err.
type fakeMail struct {
	err       error
	delivered []mailentity.Email
}

func (f *fakeMail) commands() *cqrs.Commands {
	cmds := cqrs.NewCommands()
	cqrs.HandleCommand(cmds, cqrs.HandlerFunc[command.DeliverEmail, struct{}](
		func(_ context.Context, c command.DeliverEmail) (struct{}, error) {
			f.delivered = append(f.delivered, c.Email)

			return struct{}{}, f.err
		}))

	return cmds
}

func TestMailController_Handle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		body          func(t *testing.T) json.RawMessage
		deliverErr    error
		wantErr       error
		wantPermanent bool
		wantDelivered int
	}{
		{
			name:          "a body that is not an email is poison, retrying cannot fix it",
			body:          func(*testing.T) json.RawMessage { return json.RawMessage(`"not an object"`) },
			wantPermanent: true,
			wantDelivered: 0,
		},
		{
			name: "an email this build does not know is poison",
			body: func(*testing.T) json.RawMessage {
				return json.RawMessage(`{"template":"nope","data":{}}`)
			},
			wantPermanent: true,
			wantDelivered: 0,
		},
		{
			name:          "a delivery that reports an unknown email is poison",
			body:          welcomeBody,
			deliverErr:    fmt.Errorf("render: %w", mailentity.ErrUnknownEmail),
			wantErr:       mailentity.ErrUnknownEmail,
			wantPermanent: true,
			wantDelivered: 1,
		},
		{
			name:          "a failed send is returned so the message is retried",
			body:          welcomeBody,
			deliverErr:    errSMTPDown,
			wantErr:       errSMTPDown,
			wantDelivered: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mail := &fakeMail{err: tc.deliverErr}
			c := v1.NewMailController(mail.commands(), slog.New(slog.DiscardHandler))

			err := c.Handle(context.Background(), tc.body(t))

			if tc.wantErr != nil || tc.wantPermanent {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			}

			assert.Equal(t, tc.wantPermanent, broker.IsPermanent(err))

			assert.Len(t, mail.delivered, tc.wantDelivered)
		})
	}
}
