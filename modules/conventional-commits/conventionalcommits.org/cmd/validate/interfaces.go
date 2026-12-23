// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	sdk "dagger.io/dagger"
	"dagger.io/dagger/core"
	"github.com/Khan/genqlient/graphql"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"

	"dagger/conventionalcommits-org-validate/internal/dagger"
	planner "dagger/conventionalcommits-org-validate/internal/dagger/clients/release"
)

// daggerInterfacesFiles is what DaggerInterfaces reads: the history, from
// which the release module finds the newest release and HEAD's message is
// read; the workspace's Dagger modules, whose interfaces it compares; and the
// marked pins, which tell a default an upgrade moved.
var daggerInterfacesFiles = declaration.Files{
	Inputs: pins.MarkedPatterns, DaggerModules: true, History: true,
}

// DaggerInterfaces fails when HEAD breaks a Dagger interface unmarked.
//
// It fails when HEAD's commit breaks a module's Dagger interface in a way a
// caller could break on, and its message is not marked breaking, with ! or a
// BREAKING CHANGE footer, as release.Parse reads it. A consumer calls a module
// through its Dagger functions and learns of a break from the release notes,
// which list the commits marked breaking, and from the version the mark moves.
//
// Each module's interface, as Dagger's type definitions give it, is compared
// with the one at the newest release's commit, as the release module's plan
// finds it, twice: from HEAD and from its first parent. A break HEAD shows and
// its parent does not is HEAD's own; one its parent shows already was judged
// when it landed. A merge's message is that of the commit it merges in, as
// Commits reads it. A break, as package compatibility finds one, is a removed
// or renamed module, object, function, field, argument or enum value; a
// changed argument or return type; an optional argument made required, or a
// new required argument; or a changed default. A default that holds a pin
// passes when it moves: one whose change is what the moves of the marked pins
// in its module's directory since that release make of it. A release older than
// the markers has none, so against it no default is excused.
//
// Its receipt names the release it compared against and the modules it
// compared. The newest release is the newest tag matching refs/tags/v*, as the
// release module finds it. A repository with no tag at all has not released,
// so nothing can break: the check passes, and its receipt notes that nothing
// was compared. One whose tags match none, such as per-module tags
// (path/v1.2.3) or tags without the v, cannot run, naming the pattern, since
// passing would claim its interfaces were compared when none were.
// +check
func (*ConventionalcommitsOrgValidate) DaggerInterfaces(
	ctx context.Context, ws *dagger.Workspace,
) error {
	// The check resolves what it reads through its own declaration, and
	// interfaces judges what it was given.
	scoped := daggerInterfacesFiles.Workspace(ws)

	run, err := interfaces(ctx, scoped, daggerInterfacesFiles.Git(ws).Head(),
		daggerInterfacesFiles.Source(ws))
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// daggerInterfaces is the name DaggerInterfaces' receipt gives the check that
// judged, which runs no tool but this module's own code.
const daggerInterfaces = "conventionalcommits-org-validate dagger-interfaces"

// releasePattern is the pattern the release module finds the newest release
// by.
const releasePattern = "refs/tags/v*"

// interfaces returns DaggerInterfaces' receipt for the workspace ws, whose
// HEAD is head and whose sources are src, and why it could not run, if it
// could not.
func interfaces(
	ctx context.Context, ws *dagger.Workspace, head *dagger.GitRef, src *dagger.Directory,
) (*sarif.Run, error) {
	version, err := module.Version(ctx)
	run := outcome.NewRun(daggerInterfaces, version)

	if err != nil {
		return run, err
	}

	previous, err := planner.New().Plan(ws).Previous(ctx)
	if err != nil {
		return run, err
	}

	repo := head.AsRepository()

	if previous == "" {
		tags, tagsErr := repo.Tags(ctx)
		if tagsErr != nil {
			return run, fmt.Errorf("list tags: %w", tagsErr)
		}

		return run, unreleased(run, tags)
	}

	message, err := headMessage(ctx, head)
	if err != nil {
		return run, err
	}

	parents, err := head.TargetCommit().ParentSHAs(ctx)
	if err != nil {
		return run, fmt.Errorf("read HEAD's parents: %w", err)
	}

	base, err := readAt(ctx, repo.Tag(previous).AsWorkspace(), repo.Tag(previous).Tree())
	if err != nil {
		return run, fmt.Errorf("%s: %w", previous, err)
	}

	var before []compatibility.Break

	if len(parents) > 0 {
		parent := repo.Ref(parents[0])

		at, parentErr := readAt(ctx, parent.AsWorkspace(), parent.Tree())
		if parentErr != nil {
			return run, fmt.Errorf("HEAD's parent: %w", parentErr)
		}

		before = base.breaks(&at)
	}

	now, err := readAt(ctx, ws, src)
	if err != nil {
		return run, err
	}

	for _, m := range now.modules {
		outcome.Reported(run, outcome.KindDirectory, m.Dir)
	}

	judge(run, previous, message, before, base.breaks(&now))

	return run, nil
}

// unreleased fills run for a repository whose tags, all of them, hold no
// release: with no tag at all it has not released, so it passes with a note
// that nothing was compared; with tags, none matching releasePattern, it
// returns why it cannot run.
func unreleased(run *sarif.Run, tags []string) error {
	if len(tags) > 0 {
		shown := tags[:min(len(tags), 3)]

		return fmt.Errorf("no tag matches %s, by which the newest release is found: "+
			"this repository has %d tags (%s), so no interface was compared",
			releasePattern, len(tags), strings.Join(shown, ", "))
	}

	// It reads no file: what it examined is the repository's tags, the input it
	// declares, as the outcome package's rule for such a check says.
	outcome.Reported(run, outcome.KindGitRefs, "refs/tags")
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true).AddToolExecutionNotification(
		sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID("no-release")).
			WithMessage(sarif.NewTextMessage("no tag at all, so no release: " +
				"nothing was compared, and nothing can break")))

	return nil
}

// state is what a commit gives the check: its modules' interfaces and its pins.
type state struct {
	modules []compatibility.Module
	pins    []marker.Pin
}

// readAt returns the state of ws, whose files tree holds.
func readAt(ctx context.Context, ws *core.Workspace, tree *core.Directory) (state, error) {
	modules, err := readInterfaces(ctx, ws)
	if err != nil {
		return state{}, err
	}

	ps, err := pins.Markers(ctx, directory.Tree{Directory: tree})

	return state{modules: modules, pins: ps}, err
}

// breaks returns the breaks from s, the newest release's state, to then.
func (s *state) breaks(then *state) []compatibility.Break {
	return compatibility.Compare(s.modules, then.modules, setterMoved(s.pins, then.pins))
}

// judge fills run with each break of a Dagger interface since previous, the
// newest release, that now, the breaks from HEAD, shows and before, those
// from its first parent, does not, unless message, HEAD's, is marked breaking.
func judge(run *sarif.Run, previous, message string, before, now []compatibility.Break) {
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true)

	if change, ok := release.Parse(release.Commit{Message: message}); ok && change.Breaking {
		return
	}

	judged := make(map[compatibility.Break]bool, len(before))
	for _, b := range before {
		judged[b] = true
	}

	for _, b := range now {
		if !judged[b] {
			run.Results = append(run.Results, sarif.NewRuleResult("unmarked-break").
				WithMessage(sarif.NewTextMessage(fmt.Sprintf("%s since %s, but HEAD's "+
					"message is not marked breaking: mark it, with ! or a BREAKING CHANGE "+
					"footer, so the release notes list the break", b, previous))))
		}
	}
}

// setterMoved returns whether pins moved a default of a module, given the
// marked pins at the newest release and now: whether replacing, in the
// default's old value, what each pin in the module's directory held then with
// what it holds now gives the new value. A pin is the same one when its package
// and the last key that names it are, so two versions of one package, each
// under a key of its own, move apart.
func setterMoved(were, are []marker.Pin) compatibility.SetterMoved {
	then := make(map[[2]string]*marker.Pin, len(were))
	for i := range were {
		then[identity(&were[i])] = &were[i]
	}

	return func(dir, was, is string) bool {
		moves := map[string]string{}

		for i := range are {
			now := &are[i]
			if old, ok := then[identity(now)]; ok && strings.HasPrefix(now.File, dir+"/") {
				// A default may hold the whole value, which is both, or either.
				moves[old.Version] = now.Version
				moves[old.Digest] = now.Digest
			}
		}

		moved := was

		for _, old := range slices.SortedFunc(maps.Keys(moves), longestFirst) {
			if old != "" && moves[old] != "" {
				moved = strings.ReplaceAll(moved, old, moves[old])
			}
		}

		return moved != was && moved == is
	}
}

// identity returns what tells p from every other pin of its module: its
// package, and the last key of its place, which a move keeps.
func identity(p *marker.Pin) [2]string {
	return [2]string{p.Purl, p.Symbol[strings.LastIndex(p.Symbol, ".")+1:]}
}

// longestFirst orders the longer of a and b first, so that v1.2.3-rc.1 is
// replaced before v1.2.3, which it starts with, and two as long by their text.
func longestFirst(a, b string) int {
	return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
}

// query reads a module's interface in one request: its objects, interfaces
// and enums, each type to two levels of list.
const query = `
fragment TypeFields on TypeDef {
  optional name
  asList { elementTypeDef { optional name
    asList { elementTypeDef { optional name } } } }
}
fragment FunctionFields on Function {
  name
  returnType { ...TypeFields }
  args { name defaultValue defaultPath defaultAddress typeDef { ...TypeFields } }
}
query Interface($id: ID!) {
  node(id: $id) {
    ... on Module {
      objects { asObject {
        name
        constructor { ...FunctionFields }
        functions { ...FunctionFields }
        fields { name typeDef { ...TypeFields } }
      } }
      interfaces { asInterface { name functions { ...FunctionFields } } }
      enums { asEnum { name members { name } } }
    }
  }
}`

// readInterfaces returns the interfaces of the workspace's own modules, as
// ws's configuration names them and Dagger's type definitions give them,
// sorted by name. ws may be any workspace, such as one Dagger makes of a
// commit.
func readInterfaces(ctx context.Context, ws *core.Workspace) ([]compatibility.Module, error) {
	config, err := ws.ConfigRead(ctx, core.WorkspaceConfigReadOpts{Effective: true})
	if err != nil {
		return nil, fmt.Errorf("read the workspace's configuration: %w", err)
	}

	dirs, err := toml.Modules(config)
	if err != nil {
		return nil, err
	}

	names := slices.Sorted(maps.Keys(dirs))
	modules := make([]compatibility.Module, len(names))

	g, gctx := errgroup.WithContext(ctx)
	for i, name := range names {
		g.Go(func() error {
			m, err := readModule(gctx, ws, name, dirs[name])
			if err != nil {
				return fmt.Errorf("read the interface of %s: %w", name, err)
			}

			modules[i] = m

			return nil
		})
	}

	return modules, g.Wait()
}

// readModule returns the interface of the module named name, in dir of ws.
func readModule(
	ctx context.Context, ws *core.Workspace, name, dir string,
) (compatibility.Module, error) {
	id, err := ws.ModuleSource("/" + dir).AsModule().ID(ctx)
	if err != nil {
		return compatibility.Module{}, err
	}

	var data struct {
		Node *moduleJSON `json:"node"`
	}

	resp := &graphql.Response{Data: &data}
	if err := sdk.DefaultGraphQLClient().MakeRequest(ctx, &graphql.Request{
		Query: query, OpName: "Interface", Variables: map[string]any{"id": id},
	}, resp); err != nil {
		return compatibility.Module{}, err
	}

	if len(resp.Errors) > 0 {
		return compatibility.Module{}, resp.Errors
	}

	if data.Node == nil {
		return compatibility.Module{}, fmt.Errorf("dagger returned no module for %s", dir)
	}

	return data.Node.module(name, dir), nil
}

// The JSON of the query's result.
type (
	moduleJSON struct {
		Objects []struct {
			AsObject *objectJSON `json:"asObject"`
		} `json:"objects"`
		Interfaces []struct {
			AsInterface *objectJSON `json:"asInterface"`
		} `json:"interfaces"`
		Enums []struct {
			AsEnum *struct {
				Name    string `json:"name"`
				Members []struct {
					Name string `json:"name"`
				} `json:"members"`
			} `json:"asEnum"`
		} `json:"enums"`
	}

	objectJSON struct {
		Name        string         `json:"name"`
		Constructor *functionJSON  `json:"constructor"`
		Functions   []functionJSON `json:"functions"`
		Fields      []fieldJSON    `json:"fields"`
	}

	functionJSON struct {
		Name       string   `json:"name"`
		ReturnType typeJSON `json:"returnType"`
		Args       []struct {
			Name           string   `json:"name"`
			DefaultValue   string   `json:"defaultValue"`
			DefaultPath    string   `json:"defaultPath"`
			DefaultAddress string   `json:"defaultAddress"`
			TypeDef        typeJSON `json:"typeDef"`
		} `json:"args"`
	}

	fieldJSON struct {
		Name    string   `json:"name"`
		TypeDef typeJSON `json:"typeDef"`
	}

	typeJSON struct {
		Optional bool   `json:"optional"`
		Name     string `json:"name"`
		AsList   *struct {
			ElementTypeDef typeJSON `json:"elementTypeDef"`
		} `json:"asList"`
	}
)

// module returns m as the interface of the module named name, in dir.
func (m *moduleJSON) module(name, dir string) compatibility.Module {
	out := compatibility.Module{Name: name, Dir: dir}

	for _, o := range m.Objects {
		if o.AsObject != nil {
			out.Objects = append(out.Objects, o.AsObject.object())
		}
	}

	for _, i := range m.Interfaces {
		if i.AsInterface != nil {
			out.Objects = append(out.Objects, i.AsInterface.object())
		}
	}

	for _, e := range m.Enums {
		if e.AsEnum == nil {
			continue
		}

		enum := compatibility.Enum{Name: e.AsEnum.Name}
		for _, v := range e.AsEnum.Members {
			enum.Members = append(enum.Members, v.Name)
		}

		out.Enums = append(out.Enums, enum)
	}

	return out
}

// object returns o as an Object.
func (o *objectJSON) object() compatibility.Object {
	out := compatibility.Object{Name: o.Name}
	if o.Constructor != nil {
		c := o.Constructor.function()
		out.Constructor = &c
	}

	for i := range o.Functions {
		out.Functions = append(out.Functions, o.Functions[i].function())
	}

	for _, f := range o.Fields {
		out.Fields = append(out.Fields, compatibility.Field{Name: f.Name, Type: f.TypeDef.typ()})
	}

	return out
}

// function returns f as a Function, each default as compatibility.Arg records it.
func (f *functionJSON) function() compatibility.Function {
	out := compatibility.Function{Name: f.Name, Returns: f.ReturnType.typ()}
	for _, a := range f.Args {
		def := a.DefaultValue
		switch {
		case a.DefaultPath != "":
			def = "path " + a.DefaultPath
		case a.DefaultAddress != "":
			def = "address " + a.DefaultAddress
		}

		out.Args = append(out.Args, compatibility.Arg{Name: a.Name, Type: a.TypeDef.typ(), Default: def})
	}

	return out
}

// typ returns t as a Type: a list's name is its element's, in brackets, and an
// element that may not be null ends in !.
func (t *typeJSON) typ() compatibility.Type {
	return compatibility.Type{Name: t.name(), Optional: t.Optional}
}

// name returns the name of t, as typ gives it.
func (t *typeJSON) name() string {
	if t.AsList == nil {
		return t.Name
	}

	element := &t.AsList.ElementTypeDef

	name := element.name()
	if !element.Optional {
		name += "!"
	}

	return "[" + name + "]"
}
