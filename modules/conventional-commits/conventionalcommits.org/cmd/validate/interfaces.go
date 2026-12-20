// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	sdk "dagger.io/dagger"
	"dagger.io/dagger/core"
	"github.com/Khan/genqlient/graphql"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/conventionalcommits-org-validate/internal/dagger"
	planner "dagger/conventionalcommits-org-validate/internal/dagger/clients/release"
)

// daggerInterfacesFiles is what DaggerInterfaces reads: the history, from
// which the release module finds the newest release and HEAD's message is
// read; the workspace's Dagger modules, whose interfaces it compares; and the
// pins, which tell a default a setter moved.
var daggerInterfacesFiles = declaration.Files{
	Inputs: pins.Patterns, DaggerModules: true, History: true,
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
// new required argument; or a changed default. A default that setters moved
// is a pin and passes: one whose change is what the moves of the pins in its
// module's directory since that release make of it. With no release yet,
// there is nothing to break.
// +check
func (*ConventionalcommitsOrgValidate) DaggerInterfaces(
	ctx context.Context, ws *dagger.Workspace,
) error {
	previous, err := planner.New().Plan(daggerInterfacesFiles.Workspace(ws)).Previous(ctx)
	if err != nil || previous == "" {
		return err
	}

	head := daggerInterfacesFiles.Git(ws).Head()
	repo := head.AsRepository()

	message, err := headMessage(ctx, head)
	if err != nil {
		return err
	}

	parents, err := head.TargetCommit().ParentSHAs(ctx)
	if err != nil {
		return fmt.Errorf("read HEAD's parents: %w", err)
	}

	base, err := readAt(ctx, repo.Tag(previous).AsWorkspace(), repo.Tag(previous).Tree())
	if err != nil {
		return fmt.Errorf("%s: %w", previous, err)
	}

	var before []compatibility.Break

	if len(parents) > 0 {
		parent := repo.Ref(parents[0])

		at, parentErr := readAt(ctx, parent.AsWorkspace(), parent.Tree())
		if parentErr != nil {
			return fmt.Errorf("HEAD's parent: %w", parentErr)
		}

		before = base.breaks(&at)
	}

	now, err := readAt(ctx, daggerInterfacesFiles.Workspace(ws), daggerInterfacesFiles.Source(ws))
	if err != nil {
		return err
	}

	return judge(previous, message, before, base.breaks(&now))
}

// state is what a commit gives the check: its modules' interfaces and its pins.
type state struct {
	modules []compatibility.Module
	pins    []pins.Pin
}

// readAt returns the state of ws, whose files tree holds.
func readAt(ctx context.Context, ws *core.Workspace, tree *core.Directory) (state, error) {
	modules, err := readInterfaces(ctx, ws)
	if err != nil {
		return state{}, err
	}

	ps, err := pins.Read(ctx, directory.Tree{Directory: tree})

	return state{modules: modules, pins: ps}, err
}

// breaks returns the breaks from s, the newest release's state, to then.
func (s *state) breaks(then *state) []compatibility.Break {
	return compatibility.Compare(s.modules, then.modules, setterMoved(s.pins, then.pins))
}

// judge returns an error naming each break of a Dagger interface since
// previous, the newest release, that now, the breaks from HEAD, shows and
// before, those from its first parent, does not, unless message, HEAD's, is
// marked breaking.
func judge(previous, message string, before, now []compatibility.Break) error {
	if change, ok := release.Parse(release.Commit{Message: message}); ok && change.Breaking {
		return nil
	}

	judged := make(map[compatibility.Break]bool, len(before))
	for _, b := range before {
		judged[b] = true
	}

	var errs []error

	for _, b := range now {
		if !judged[b] {
			errs = append(errs, errors.New(b.String()))
		}
	}

	if len(errs) == 0 {
		return nil
	}

	return errors.Join(append([]error{fmt.Errorf("HEAD breaks %d parts of a Dagger interface "+
		"since %s, but its message is not marked breaking: mark it, with ! or a BREAKING "+
		"CHANGE footer, so the release notes list the break", len(errs), previous)}, errs...)...)
}

// setterMoved returns whether setters moved a default of a module, given the
// pins at the newest release and now: whether replacing, in the default's old
// value, what each setter of a pin in the module's directory wrote then with
// what it writes now gives the new value. A setter writes one value, so each
// moves once.
func setterMoved(were, are []pins.Pin) compatibility.SetterMoved {
	then := make(map[string]string, len(were))
	for i := range were {
		then[were[i].Setter] = were[i].Pinned()
	}

	return func(dir, was, is string) bool {
		moves := map[string]string{}

		for i := range are {
			p := &are[i]
			if old, ok := then[p.Setter]; ok && old != "" && old != p.Pinned() &&
				strings.HasPrefix(p.File, dir+"/") {
				moves[old] = p.Pinned()
			}
		}

		moved := was
		for _, old := range slices.Sorted(maps.Keys(moves)) {
			moved = strings.ReplaceAll(moved, old, moves[old])
		}

		return moved != was && moved == is
	}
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
