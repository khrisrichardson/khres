// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package compatibility

import (
	"slices"
	"strings"
	"testing"
)

// str is the name of Dagger's string type.
const str = "String"

// base is a module's interface at the base commit, which each case changes.
func base() []Module {
	return []Module{{
		Name: "tool", Dir: "modules/tool",
		Objects: []Object{{
			Name:        "Tool",
			Constructor: &Function{Name: "", Returns: Type{Name: "Tool"}},
			Functions: []Function{{
				Name:    "Run",
				Returns: Type{Name: str},
				Args: []Arg{
					{Name: "ws", Type: Type{Name: injected}},
					{Name: "path", Type: Type{Name: str, Optional: true}, Default: `"."`},
					{Name: "args", Type: Type{Name: "[String!]"}},
					{Name: "version", Type: Type{Name: str, Optional: true}, Default: `"v1.2.3"`},
				},
			}},
			Fields: []Field{{Name: "Version", Type: Type{Name: str, Optional: true}}},
		}},
		Enums: []Enum{{Name: "Mode", Members: []string{"FAST", "SLOW"}}},
	}}
}

// pinMoved reports a pin of modules/tool moved from v1.2.3 to v1.3.0.
func pinMoved(dir, was, is string) bool {
	return dir == "modules/tool" && strings.ReplaceAll(was, "v1.2.3", "v1.3.0") == is
}

// TestCompare checks the controls: what a caller of the base could break on
// is reported, and what it could not is not.
func TestCompare(t *testing.T) {
	run := func(m *Module) *Function { return &m.Objects[0].Functions[0] }

	for _, c := range []struct {
		name   string
		change func(m *Module)
		want   []string
	}{
		{"unchanged", func(*Module) {}, nil},
		{"a removed argument", func(m *Module) {
			run(m).Args = slices.Delete(run(m).Args, 1, 2)
		}, []string{"tool: Tool.Run(path): the argument was removed"}},
		{"a new optional argument", func(m *Module) {
			quiet := Arg{Name: "quiet", Type: Type{Name: "Boolean", Optional: true}}
			run(m).Args = append(run(m).Args, quiet)
		}, nil},
		{"a new required argument", func(m *Module) {
			run(m).Args = append(run(m).Args, Arg{Name: "quiet", Type: Type{Name: "Boolean"}})
		}, []string{"tool: Tool.Run(quiet): a required argument was added"}},
		{"a new workspace argument, which Dagger fills", func(m *Module) {
			run(m).Args = append(run(m).Args, Arg{Name: "source", Type: Type{Name: injected}})
		}, nil},
		{"a changed default that no setter writes", func(m *Module) {
			run(m).Args[1].Default = `"src"`
		}, []string{`tool: Tool.Run(path): the default "." became "src"`}},
		{"a moved pin", func(m *Module) {
			run(m).Args[3].Default = `"v1.3.0"`
		}, nil},
		{"an optional argument made required", func(m *Module) {
			run(m).Args[1].Type.Optional = false
			run(m).Args[1].Default = ""
		}, []string{
			`tool: Tool.Run(path): the argument became required`,
			`tool: Tool.Run(path): the default "." became none`,
		}},
		{"a required argument made optional", func(m *Module) {
			run(m).Args[2].Type.Optional = true
		}, nil},
		{"a changed argument type", func(m *Module) {
			run(m).Args[2].Type.Name = "[String]"
		}, []string{"tool: Tool.Run(args): the type [String!] became [String]"}},
		{"a nullable result", func(m *Module) {
			run(m).Returns.Optional = true
		}, []string{"tool: Tool.Run: the type String became nullable"}},
		{"a non-null field", func(m *Module) {
			m.Objects[0].Fields[0].Type.Optional = false
		}, nil},
		{"a renamed function", func(m *Module) {
			run(m).Name = "Execute"
		}, []string{"tool: Tool.Run: the function was removed"}},
		{"a removed field", func(m *Module) {
			m.Objects[0].Fields = nil
		}, []string{"tool: Tool.Version: the field was removed"}},
		{"a removed enum value", func(m *Module) {
			m.Enums[0].Members = m.Enums[0].Members[:1]
		}, []string{"tool: Mode.SLOW: the enum value was removed"}},
		{"a new function and enum value", func(m *Module) {
			m.Objects[0].Functions = append(m.Objects[0].Functions, Function{Name: "Check"})
			m.Enums[0].Members = append(m.Enums[0].Members, "AUTO")
		}, nil},
		{"a changed constructor argument", func(m *Module) {
			m.Objects[0].Constructor.Args = []Arg{{Name: "token", Type: Type{Name: "Secret"}}}
		}, []string{"tool: Tool(token): a required argument was added"}},
		{"a removed object", func(m *Module) {
			m.Objects = nil
		}, []string{"tool: Tool: the object was removed"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			head := base()
			c.change(&head[0])

			breaks := Compare(base(), head, pinMoved)

			got := make([]string, 0, len(breaks))
			for _, b := range breaks {
				got = append(got, b.String())
			}

			if !slices.Equal(got, c.want) {
				t.Errorf("Compare() = %q, want %q", got, c.want)
			}
		})
	}
}

// TestCompareRemovedModule checks that a module the head no longer has is a
// break, and one it adds is not.
func TestCompareRemovedModule(t *testing.T) {
	head := []Module{{Name: "other", Dir: "modules/other"}}

	got := Compare(base(), head, nil)
	if len(got) != 1 || got[0].String() != "tool: the module was removed" {
		t.Errorf("Compare() = %v, want the removal of tool alone", got)
	}
}
