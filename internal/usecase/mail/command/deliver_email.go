// Package command holds the mail domain's command, with its handler.
package command

import (
	"context"
	"fmt"

	mailentity "github.com/m7medvision/go-clean-template/internal/entity/mail"
	mailrepo "github.com/m7medvision/go-clean-template/internal/repo/mail"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

// DeliverEmail renders Email and sends it. Only the worker sends it, for each message on
// mailentity.EmailQueue. Mail holds no state, so there is no aggregate and nothing is stored: the
// delivery is the side effect. A render error will not go away on a retry; the caller tells it apart
// with errors.Is(err, mailentity.ErrUnknownEmail) for an email no template exists for.
type DeliverEmail struct {
	cqrs.Command[struct{}]

	Email mailentity.Email
}

type DeliverEmailHandler struct {
	Renderer mailrepo.MailRenderer
	Mailer   mailrepo.Mailer
}

func (h DeliverEmailHandler) Handle(ctx context.Context, cmd DeliverEmail) (struct{}, error) {
	msg, err := h.Renderer.Render(ctx, cmd.Email)
	if err != nil {
		return struct{}{}, fmt.Errorf("DeliverEmail - h.Renderer.Render: %w", err)
	}

	if err = h.Mailer.Send(ctx, msg); err != nil {
		return struct{}{}, fmt.Errorf("DeliverEmail - h.Mailer.Send: %w", err)
	}

	return struct{}{}, nil
}
