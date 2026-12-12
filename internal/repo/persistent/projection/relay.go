package projection

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

const (
	// WakeTopic is the JetStream subject the relay publishes after a committed append. The broker
	// also uses it as the stream name, which cannot contain a dot. The message id is the outbox
	// row's id, so a publish that is retried inside the broker's duplicate window is delivered once.
	WakeTopic = "projection-wake"

	_relayBatch = 32
	_relayIdle  = 50 * time.Millisecond
	_relayRetry = time.Second
)

// Publisher publishes one message. *broker.Broker implements it. The application never does: only
// the worker relays.
type Publisher interface {
	Publish(ctx context.Context, topic, id string, body []byte) error
}

// Relay publishes outbox rows to WakeTopic and deletes each one in the same transaction that
// claimed it. Two relays skip rows the other holds, so a row is published once. It returns when
// ctx ends. A broker that cannot be reached leaves the rows in place; the runner's poll still
// advances the projections.
func Relay(ctx context.Context, db *antdb.DB, pub Publisher, l *slog.Logger) error {
	for ctx.Err() == nil {
		n, err := publishBatch(ctx, db, pub)
		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			l.WarnContext(ctx, "projection - relay failed; the rows stay for the next attempt", "error", err)

			select {
			case <-ctx.Done():
			case <-time.After(_relayRetry):
			}

			continue
		}

		if n == 0 {
			select {
			case <-ctx.Done():
			case <-time.After(_relayIdle):
			}
		}
	}

	return nil
}

// publishBatch claims up to one batch of outbox rows, publishes each, and deletes it. A failure
// rolls the claim back. A message that was published before the rollback is dropped by the broker
// when the same id is published again.
func publishBatch(ctx context.Context, db *antdb.DB, pub Publisher) (int, error) {
	var n int

	err := db.InTx(ctx, func(ctx context.Context) error {
		rows, err := db.Context(ctx).Outboxes.
			OrderBy(&models.Outboxes.ID).
			Limit(_relayBatch).
			ForUpdate().SkipLocked().
			All(ctx)
		if err != nil {
			return fmt.Errorf("Outboxes.All: %w", err)
		}

		for _, row := range rows {
			id := strconv.FormatInt(row.ID, 10)
			if err = pub.Publish(ctx, WakeTopic, id, []byte(id)); err != nil {
				return fmt.Errorf("publish %s: %w", id, err)
			}

			if _, err = db.Context(ctx).Outboxes.Where(ant.Eq(&models.Outboxes.ID, row.ID)).Delete(ctx); err != nil {
				return fmt.Errorf("Outboxes.Delete %s: %w", id, err)
			}

			n++
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("projection - relay: %w", err)
	}

	return n, nil
}
