package passkey

import (
	"github.com/m7medvision/go-clean-template/internal/repo"
	passkeyrepo "github.com/m7medvision/go-clean-template/internal/repo/passkey"
	userrepo "github.com/m7medvision/go-clean-template/internal/repo/user"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/command"
	"github.com/m7medvision/go-clean-template/internal/usecase/passkey/query"
	"github.com/m7medvision/go-clean-template/pkg/cqrs"
)

type Deps struct {
	Ceremony passkeyrepo.PasskeyCeremony
	Store    repo.EventStore
	Users    userrepo.UserReadModel
	Passkeys passkeyrepo.PasskeyReadModel
	Guard    passkeyrepo.ChallengeGuard
	Sessions repo.SessionIssuer
}

// Register takes Deps, and registers the sign-in handler, by pointer: gocritic's hugeParam refuses
// structs this size by value.
func Register(cmds *cqrs.Commands, qs *cqrs.Queries, d *Deps) {
	cqrs.HandleCommand(cmds, command.FinishPasskeyRegistrationHandler{Ceremony: d.Ceremony, Store: d.Store})
	cqrs.HandleCommand(cmds, command.RenamePasskeyHandler{Store: d.Store})
	cqrs.HandleCommand(cmds, command.DeletePasskeyHandler{Store: d.Store})
	cqrs.HandleCommand(cmds, &command.FinishPasskeyLoginHandler{
		Ceremony: d.Ceremony, Store: d.Store, Users: d.Users, Guard: d.Guard, Sessions: d.Sessions,
	})

	cqrs.HandleQuery(qs, query.BeginPasskeyRegistrationHandler{Ceremony: d.Ceremony, Users: d.Users, Passkeys: d.Passkeys})
	cqrs.HandleQuery(qs, query.BeginPasskeyLoginHandler{Ceremony: d.Ceremony})
	cqrs.HandleQuery(qs, query.ListPasskeysHandler{Passkeys: d.Passkeys})
	cqrs.HandleQuery(qs, query.GetPasskeyHandler{Passkeys: d.Passkeys})
}
