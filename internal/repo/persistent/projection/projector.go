package projection

import (
	"context"
	"fmt"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"github.com/m7medvision/go-clean-template/internal/repo"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
)

// Projector is a subscriber that writes nothing but its own read-model tables, so writes wait for
// it and it can be rebuilt from the first event.
type Projector interface {
	repo.Subscriber
	// Tables are what a rebuild empties.
	Tables() []string
}

// ProjectFunc applies one event to a read model's tables through db, which is the transaction the
// runner opened when it carries one. An event it has no case for is entity.ErrUnhandledEvent.
type ProjectFunc func(ctx context.Context, db *models.AppDB, e *entity.RecordedEvent) error

type projector struct {
	name    string
	tables  []string
	handles []entity.Event
	db      *antdb.DB
	project ProjectFunc
}

// NewProjector returns the projector called name, which keeps tables up to date from the events of
// the types handles lists: project applies each one through the transaction the runner's context
// carries, so the rows commit with the checkpoint's move.
func NewProjector(name string, tables []string, handles []entity.Event, db *antdb.DB, project ProjectFunc) Projector {
	return &projector{name: name, tables: tables, handles: handles, db: db, project: project}
}

func (p *projector) Name() string {
	return p.name
}

func (p *projector) Tables() []string {
	return p.tables
}

func (p *projector) Handles() []entity.Event {
	return p.handles
}

func (p *projector) Handle(ctx context.Context, e *entity.RecordedEvent) error {
	if err := p.project(ctx, p.db.Context(ctx), e); err != nil {
		return fmt.Errorf("projection - %s projector: %w", p.name, err)
	}

	return nil
}
