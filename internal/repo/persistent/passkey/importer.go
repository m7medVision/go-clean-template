package passkey

import (
	"context"
	"fmt"

	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
)

// Importer turns every webauthn_credentials row stored before passkeys stored events into its
// stream's first event, PasskeyImported. eventstore.Backfill runs it once, inside its transaction.
type Importer struct {
	db *antdb.DB
}

var _ eventstore.Importer = (*Importer)(nil)

func NewImporter(db *antdb.DB) *Importer {
	return &Importer{db: db}
}

func (*Importer) Domain() string {
	return "passkey"
}

func (i *Importer) Import(ctx context.Context) ([]eventstore.Import, error) {
	return imports(ctx, i.db.Context(ctx))
}

func imports(ctx context.Context, db *models.AppDB) ([]eventstore.Import, error) {
	rows, err := db.WebauthnCredentials.
		OrderBy(&models.WebauthnCredentials.CreatedAt).
		ThenBy(&models.WebauthnCredentials.ID).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("PasskeyImporter - WebauthnCredentials.All: %w", err)
	}

	return importsFrom(rows), nil
}

func importsFrom(rows []*models.WebauthnCredential) []eventstore.Import {
	imports := make([]eventstore.Import, len(rows))
	for j, row := range rows {
		passkey := toEntity(row)
		imports[j] = eventstore.Import{Aggregate: passkeyentity.ImportPasskeyAggregate(&passkey)}
	}

	return imports
}
