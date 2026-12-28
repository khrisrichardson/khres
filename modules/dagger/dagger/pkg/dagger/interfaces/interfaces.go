// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package interfaces reads the interfaces of a workspace's Dagger modules, as
// Dagger's type definitions give them: each module's objects, with their
// constructors, functions, arguments and fields, and its enumerations.
//
// It rests on compatibility, whose types it returns, and dagger/toml.
package interfaces

import (
	"context"
	"fmt"
	"maps"
	"slices"

	sdk "dagger.io/dagger"
	"dagger.io/dagger/core"
	"github.com/Khan/genqlient/graphql"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
)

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

// Read returns the interfaces of the workspace's own modules, as
// ws's configuration names them and Dagger's type definitions give them,
// sorted by name. ws may be any workspace, such as one Dagger makes of a
// commit.
func Read(ctx context.Context, ws *core.Workspace) ([]compatibility.Module, error) {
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
		return compatibility.Module{}, fmt.Errorf("query the interface: %w", err)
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
