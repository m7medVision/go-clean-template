package task

import (
	"context"
	"fmt"

	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
)

// Importer turns every tasks row written before tasks stored events into its stream's first
// event, TaskImported. eventstore.Backfill runs it once, inside its transaction.
type Importer struct {
	db *antdb.DB
}

var _ eventstore.Importer = (*Importer)(nil)

func NewImporter(db *antdb.DB) *Importer {
	return &Importer{db: db}
}

func (*Importer) Domain() string {
	return "task"
}

func (i *Importer) Import(ctx context.Context) ([]eventstore.Import, error) {
	return imports(ctx, i.db.Context(ctx))
}

func imports(ctx context.Context, db *models.AppDB) ([]eventstore.Import, error) {
	rows, err := db.Tasks.OrderBy(&models.Tasks.CreatedAt).ThenBy(&models.Tasks.ID).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("TaskImporter - Tasks.All: %w", err)
	}

	return importsFrom(rows), nil
}

func importsFrom(rows []*models.Task) []eventstore.Import {
	imports := make([]eventstore.Import, len(rows))
	for j, row := range rows {
		task := toEntity(row)
		imports[j] = eventstore.Import{Aggregate: taskentity.ImportTaskAggregate(&task)}
	}

	return imports
}
