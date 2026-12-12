package projection

import (
	"context"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/skudra-go/ant"
)

// Checkpoints reads how far the projectors have got, for the app's wait step.
type Checkpoints struct {
	db *antdb.DB
}

var _ repo.ProjectionCheckpoints = (*Checkpoints)(nil)

func NewCheckpoints(db *antdb.DB) *Checkpoints {
	return &Checkpoints{db: db}
}

// Reached reports whether every projector in names has handled the event at position. A projector
// that has not started yet has no checkpoint, and so has not reached it.
func (c *Checkpoints) Reached(ctx context.Context, names []string, position int64) (bool, error) {
	if len(names) == 0 {
		return true, nil
	}

	n, err := c.db.Context(ctx).ProjectionCheckpoints.
		Where(
			ant.In(&models.ProjectionCheckpoints.Name, names...),
			ant.Gte(&models.ProjectionCheckpoints.Position, position),
		).
		Count(ctx)
	if err != nil {
		return false, fmt.Errorf("projection - Checkpoints - Reached: %w", err)
	}

	return int(n) == len(names), nil
}
