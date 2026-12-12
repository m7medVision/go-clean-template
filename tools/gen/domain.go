package main

import (
	"bytes"
	"context"
	"fmt"
	"go/token"
	"io"
	"os"

	"github.com/m7medvision/go-clean-template/tools/gen/edit"
	"github.com/m7medvision/go-clean-template/tools/gen/names"
	"github.com/m7medvision/go-clean-template/tools/gen/rules"
	"github.com/m7medvision/go-clean-template/tools/gen/templates"
)

// domainLayers are the layers of a new domain, from the entity out; a transport's layers name it,
// and run only when it was asked for. Every file they create copies the task file at its path, and
// three lists in the app gain the domain: the event types, the modules and, with GraphQL, the root
// resolver.
func domainLayers() []layer {
	return []layer{
		// The read shape and its sentinels, the aggregate, its events and the aggregate's test,
		// each in the domain's own package.
		{creates: []string{"internal/entity/{{.Name.Pkg}}/*.tmpl"}, edits: editEventTypes},
		// The model and its probe, the read model's contract (which make mock mocks) and the read
		// model over them, and the projector that writes the table, with its test. The model joins
		// AppDB, and a rebuild learns to empty the table.
		{creates: []string{
			"internal/repo/persistent/models/*.tmpl",
			"internal/repo/{{.Name.Pkg}}/*.tmpl", "internal/repo/persistent/{{.Name.Pkg}}/*.tmpl",
		}, edits: editModel},
		// The commands and queries, as stubs with their tests, and the Register that puts them on
		// the buses.
		{creates: []string{
			"internal/usecase/{{.Name.Pkg}}/*.tmpl",
			"internal/usecase/{{.Name.Pkg}}/command/*.tmpl", "internal/usecase/{{.Name.Pkg}}/query/*.tmpl",
		}},
		// The factory that builds the create command with fake values, for seeders and tests.
		{creates: []string{"internal/factory/{{.Name.Pkg}}/*.tmpl"}},
		// The domain's module, which both binaries install: its handlers, projector and transports.
		{creates: []string{"internal/app/*.tmpl"}, edits: editModules},
		{transport: "rest", creates: []string{
			controllerTemplates("rest") + "/routes.go.tmpl",
			controllerTemplates("rest") + "/api/*.tmpl",
			controllerTemplates("rest") + "/command/*.tmpl",
			controllerTemplates("rest") + "/query/*.tmpl",
			controllerTemplates("rest") + "/*_test.go.tmpl",
		}},
		// The service's .proto, which make proto-v1 compiles, and the server that forwards to the
		// command and query handlers.
		{transport: "grpc", creates: []string{
			rules.ProtoDir + "/*.tmpl",
			controllerTemplates("grpc") + "/server.go.tmpl",
			controllerTemplates("grpc") + "/api/*.tmpl",
			controllerTemplates("grpc") + "/command/*.tmpl",
			controllerTemplates("grpc") + "/query/*.tmpl",
			controllerTemplates("grpc") + "/*_test.go.tmpl",
		}},
		// The domain's types and one schema file per field, which make graphql compiles, and their
		// resolvers, split into command and query packages.
		{transport: "graphql", creates: []string{
			rules.SchemaDir() + "/*.tmpl",
			controllerTemplates("graphql") + "/command/*.tmpl",
			controllerTemplates("graphql") + "/query/*.tmpl",
			controllerTemplates("graphql") + "/*_test.go.tmpl",
		}, edits: editGraphQL},
		// The integration test, of every transport the domain has.
		{creates: []string{"integration-test/*.tmpl"}},
	}
}

// editEventTypes adds the domain's events to catalog.EventTypes, so the store can decode them, and
// imports the domain's entity package the call names.
func editEventTypes(pl *planner) {
	const file = "internal/entity/catalog/catalog.go"

	editFile(pl, file, edit.ParseGo,
		func(g *edit.Go) ([]edit.Insertion, error) {
			return one(g.AppendArg("EventTypes", "slices.Concat", pl.text(file+".EventTypes")))
		},
		func(g *edit.Go) ([]edit.Insertion, error) {
			return g.Import(pl.data.Module + "/internal/entity/" + pl.data.Name.Pkg)
		},
	)
}

// editModel adds the domain's table to AppDB and teaches a rebuild to empty it.
func editModel(pl *planner) {
	editFile(pl, "internal/repo/persistent/models/models.go", edit.ParseGo, func(g *edit.Go) ([]edit.Insertion, error) {
		return one(g.AppendField("AppDB", pl.text("internal/repo/persistent/models/models.go.AppDB")))
	})
	editFile(pl, "internal/repo/persistent/projection/rebuild.go", edit.ParseGo, func(g *edit.Go) ([]edit.Insertion, error) {
		return one(g.BeforeUniqueLine("emptyTable", "default:", pl.text("internal/repo/persistent/projection/rebuild.go.emptyTable")))
	})
}

// editModules adds the domain's module to the list both binaries install.
func editModules(pl *planner) {
	editFile(pl, "internal/app/modules.go", edit.ParseGo, func(g *edit.Go) ([]edit.Insertion, error) {
		return one(g.AppendElement("modules", "[]module", pl.text("internal/app/modules.go.modules")))
	})
}

// editGraphQL joins the domain's resolvers to the root and binds its read shape in gqlgen.yml.
func editGraphQL(pl *planner) {
	editResolver(pl)
	editAutobind(pl)
}

// editAutobind adds the domain's entity package to gqlgen's autobind list, so the schema type of
// the read shape binds to that package instead of a generated model.
func editAutobind(pl *planner) {
	const file = "internal/controller/graphql/gqlgen.yml"

	src, err := pl.repo.Read(file)
	if err != nil {
		pl.fail(err)

		return
	}

	at := bytes.Index(src, []byte("autobind:\n"))
	if at < 0 {
		pl.fail(fmt.Errorf("%w: %s: found autobind 0 times", edit.ErrAnchor, file))

		return
	}

	line := "  - " + pl.data.Module + "/internal/entity/" + pl.data.Name.Pkg + "\n"
	pl.plan.Edit(file, src, edit.Insertion{Offset: at + len("autobind:\n"), Text: line})
}

// editResolver joins the domain's Query and Mutation to the root resolver: their aliases, their
// embeds, the statements in newResolver that fill them in, and the imports of the command and
// query packages.
func editResolver(pl *planner) {
	root := rules.ControllerRoot("graphql")
	resolver := root + "/resolver.go"

	editFile(pl, resolver, edit.ParseGo,
		func(g *edit.Go) ([]edit.Insertion, error) {
			return one(g.BeforeBlockEnd(token.TYPE, pl.text(resolver+".type")))
		},
		func(g *edit.Go) ([]edit.Insertion, error) {
			return one(g.AppendField("query", pl.text(resolver+".query")))
		},
		func(g *edit.Go) ([]edit.Insertion, error) {
			return one(g.AppendField("mutation", pl.text(resolver+".mutation")))
		},
		func(g *edit.Go) ([]edit.Insertion, error) {
			return one(g.AfterLastStmt("newResolver", edit.Call("*.New"), pl.text(resolver+".newResolver")))
		},
		func(g *edit.Go) ([]edit.Insertion, error) {
			dir := pl.data.Module + "/" + rules.ControllerDir("graphql", pl.data.Name.Pkg)

			commandImp, err := g.ImportAs(dir+"/command", pl.data.Name.Pkg+"command")
			if err != nil {
				return nil, err
			}

			queryImp, err := g.ImportAs(dir+"/query", pl.data.Name.Pkg+"query")
			if err != nil {
				return nil, err
			}

			return append(commandImp, queryImp...), nil
		},
	)
}

// newDomain plans the files of a whole domain and writes them, or prints them on a dry run.
func newDomain(ctx context.Context, req *domainRequest, stdout io.Writer) error {
	n, err := names.Parse(req.name, req.plural)
	if err != nil {
		return err
	}

	r := rules.Open(req.root)
	if err := rules.DomainFree(ctx, r, &n); err != nil {
		return err
	}

	pl, err := planDomain(r, &n, req.transports)
	if err != nil {
		return err
	}

	if err := rules.IdentifiersFree(r, &n, pl.plan); err != nil {
		return err
	}

	root, err := os.OpenRoot(req.root)
	if err != nil {
		return fmt.Errorf("open %s: %w", req.root, err)
	}
	defer root.Close()

	return execute(ctx, r, root, pl, req.dryRun, stdout)
}

// planDomain plans every layer of the domain n that runs for transports, against the repository r.
// What it runs into is in the planner's errs, for the rules.
func planDomain(r rules.Repo, n *names.Name, transports []string) (*planner, error) {
	pl, err := newPlanner(r, _domainSet, "new-domain "+n.Kebab, &templates.Data{Name: *n, Transports: transports})
	if err != nil {
		return nil, err
	}

	pl.run(domainLayers(), transports)

	return pl, nil
}
