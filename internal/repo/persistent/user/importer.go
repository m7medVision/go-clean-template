package user

import (
	"context"
	"fmt"

	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
)

// Importer turns every users row written before users stored events, with its identities, into its
// stream's first event, UserImported, and claims the user's email, username and identities.
// eventstore.Backfill runs it once, inside its transaction, so the read joins that transaction.
type Importer struct {
	db *antdb.DB
}

var _ eventstore.Importer = (*Importer)(nil)

func NewImporter(db *antdb.DB) *Importer {
	return &Importer{db: db}
}

func (*Importer) Domain() string {
	return "user"
}

func (i *Importer) Import(ctx context.Context) ([]eventstore.Import, error) {
	return imports(ctx, i.db.Context(ctx))
}

func imports(ctx context.Context, db *models.AppDB) ([]eventstore.Import, error) {
	rows, err := db.Users.OrderBy(&models.Users.CreatedAt).ThenBy(&models.Users.ID).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("UserImporter - Users.All: %w", err)
	}

	links, err := db.UserIdentities.OrderBy(&models.UserIdentities.UserID).ThenBy(&models.UserIdentities.CreatedAt).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("UserImporter - UserIdentities.All: %w", err)
	}

	return importsFrom(rows, links), nil
}

// importsFrom pairs each user with the identities stored for it, in the order the rows were stored.
func importsFrom(rows []*models.User, links []*models.UserIdentity) []eventstore.Import {
	identities := make(map[string][]userentity.UserIdentity, len(links))
	for _, l := range links {
		identities[l.UserID.String()] = append(identities[l.UserID.String()],
			userentity.UserIdentity{Issuer: l.Issuer, Subject: l.Subject, CreatedAt: l.CreatedAt})
	}

	imports := make([]eventstore.Import, len(rows))
	for j, row := range rows {
		user := toEntity(row)
		aggregate, claims := userentity.ImportUserAggregate(&user, identities[user.ID])
		imports[j] = eventstore.Import{Aggregate: aggregate, Claims: claims}
	}

	return imports
}
