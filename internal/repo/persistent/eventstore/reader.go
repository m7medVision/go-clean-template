package eventstore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo/eventcodec"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// _scratchPattern matches the scratch streams, whose IDs start with an underscore: the store's own
// tests write them.
const _scratchPattern = `\_%`

// Reader reads the whole store in position order, for the projection runner.
type Reader struct {
	db             *antdb.DB
	codec          *eventcodec.Codec
	includeScratch bool
}

// NewReader returns a reader decoding events with codec. It skips scratch streams, whose IDs start
// with an underscore.
func NewReader(db *antdb.DB, codec *eventcodec.Codec) *Reader {
	return &Reader{db: db, codec: codec}
}

// IncludingScratch returns a reader that also reads scratch streams: the store's own tests use it,
// the worker never does.
func (r *Reader) IncludingScratch() *Reader {
	c := *r
	c.includeScratch = true

	return &c
}

// ReadAll returns at most limit events after position after, decoded to their current versions.
func (r *Reader) ReadAll(ctx context.Context, after int64, limit int) ([]entity.RecordedEvent, error) {
	q := r.db.Context(ctx).Events.Where(ant.Gt(&models.Events.Position, after))

	if !r.includeScratch {
		q = q.Where(ant.Not(ant.Like(&models.Events.StreamID, _scratchPattern)))
	}

	rows, err := q.OrderBy(&models.Events.Position).Limit(limit).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("Reader - ReadAll - Events.All: %w", err)
	}

	events := make([]entity.RecordedEvent, 0, len(rows))

	for _, row := range rows {
		e, err := r.codec.Decode(eventcodec.Stored{Type: row.Type, SchemaVersion: int(row.SchemaVersion), Payload: row.Payload})
		if err != nil {
			return nil, fmt.Errorf("Reader - ReadAll at %d: %w", row.Position, err)
		}

		var md entity.Metadata
		if err = json.Unmarshal(row.Metadata, &md); err != nil {
			return nil, fmt.Errorf("Reader - ReadAll at %d - metadata: %w", row.Position, err)
		}

		events = append(events, entity.RecordedEvent{
			Position:      row.Position,
			StreamID:      row.StreamID,
			StreamVersion: int(row.StreamVersion),
			Event:         e,
			Metadata:      md,
			RecordedAt:    row.RecordedAt,
		})
	}

	return events, nil
}
