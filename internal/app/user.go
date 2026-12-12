package app

import (
	"log/slog"

	pb "github.com/m7medvision/go-clean-template/docs/proto/v1"
	grpcuser "github.com/m7medvision/go-clean-template/internal/controller/grpc/v1/user"
	restuser "github.com/m7medvision/go-clean-template/internal/controller/restapi/v1/user"
	"github.com/m7medvision/go-clean-template/internal/repo"
	analyticsport "github.com/m7medvision/go-clean-template/internal/repo/analytics"
	"github.com/m7medvision/go-clean-template/internal/repo/notify"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/eventstore"
	persistUserRepo "github.com/m7medvision/go-clean-template/internal/repo/persistent/user"
	"github.com/m7medvision/go-clean-template/internal/repo/session"
	"github.com/m7medvision/go-clean-template/internal/usecase/user"
	userevent "github.com/m7medvision/go-clean-template/internal/usecase/user/event"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
	"google.golang.org/grpc"
)

// userModule is the user domain: sign-up and password sign-in, its importer and projector, the
// welcome email that follows a sign-up, and its REST and gRPC operations.
func userModule() module {
	return module{
		handlers: func(d *deps, b cqrs.Buses) error {
			user.Register(b.Commands, b.Queries, user.Deps{
				Store: d.store, Users: persistUserRepo.NewReadModel(d.db), Sessions: session.New(d.tokens),
			})

			return nil
		},
		importer: func(db *antdb.DB) eventstore.Importer { return persistUserRepo.NewImporter(db) },
		rest:     restuser.NewRoutes,
		grpc: func(s grpc.ServiceRegistrar, b cqrs.Buses, l *slog.Logger) {
			pb.RegisterAuthServiceServer(s, grpcuser.New(b, l))
		},
		grpcPublic: grpcuser.PublicMethods(),
		projector:  persistUserRepo.NewProjector,
		eventHandlers: func(d *deps) []repo.Subscriber {
			welcome := userevent.SendWelcomeEmail{Notifier: notify.New(d.broker, d.cfg.App.LoginURL())}

			return append([]repo.Subscriber{welcome},
				capture(d, func(a analyticsport.Analytics) repo.Subscriber { return userevent.CaptureUser{Analytics: a} })...)
		},
	}
}
