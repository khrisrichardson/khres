// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// The generators the tests hold to what they declare, each by its name.
const (
	update   = "go/update"
	port     = "talos/port"
	replaces = "workspace/replaces"
)

// goMods declares an output of each of parts in the workspace's go.mod files.
func goMods(parts ...declaration.Part) model.Files {
	var f model.Files
	for _, p := range parts {
		f.Outputs = append(f.Outputs, declaration.Output{
			Kind: declaration.Shared, Paths: []string{declaration.GoMods}, Part: p,
		})
	}

	return f
}

// goModDeclarations are what the generators of go.mod declare: update owns the
// direct requirements, port the held versions, and replaces the workspace
// replaces; update and port tidy.
var goModDeclarations = ownership.Declarations{
	update:   goMods(GoRequires(), Tidy()),
	port:     goMods(GoReplaces(), Tidy()),
	replaces: goMods(workspace.Replaces()),
}

// A change a generator makes to go.mod, and whether it may make it.
type change struct {
	name, generator, after string
	ok                     bool
}

// Each part is registered by this package's import path and its name.
func TestPartsRegistered(t *testing.T) {
	if err := declaration.RefusedParts(); err != nil {
		t.Fatal(err)
	}

	importPath := reflect.TypeFor[change]().PkgPath()
	for _, name := range []string{"GoRequires", "GoReplaces", "Tidy"} {
		if _, ok := declaration.RegisteredPart(declaration.PartKey{
			ImportPath: importPath, Name: name,
		}); !ok {
			t.Errorf("%s.%s is not registered", importPath, name)
		}
	}
}

// Generators that each tidy a module may change what tidying derives, but not
// a direct requirement another owns, or a version another holds; the owner of
// the workspace replaces may change them, but not a held version, and the
// owners of the requirements and held versions may not change them.
func TestGoModuleParts(t *testing.T) {
	b, err := os.ReadFile("testdata/port.go.mod")
	if err != nil {
		t.Fatal(err)
	}

	before := string(b)

	const (
		direct = "\tdagger.io/dagger v1.0.0-beta.31\n"
		held   = "github.com/google/uuid => github.com/google/uuid v1.6.0"
		local  = "\tgithub.com/khrisrichardson/khres/modules/git/git => ../../../../git/git\n"
	)

	moved := func(from, to string) string {
		if !strings.Contains(before, from) {
			t.Fatalf("the fixture has no %q", from)
		}

		return strings.Replace(before, from, to, 1)
	}
	requirement := moved(direct, "\tdagger.io/dagger v1.0.0-beta.32\n")
	version := moved(held, "github.com/google/uuid => github.com/google/uuid v1.6.1")
	dropped := moved(local, "")

	for _, c := range []change{
		{"update moves a direct requirement", update, requirement, true},
		{"update moves a held version", update, version, false},
		{"port moves a held version", port, version, true},
		{"port moves a direct requirement", port, requirement, false},
		{
			"port tidies in a direct requirement", port,
			moved(direct, direct+"\tgo.opentelemetry.io/otel v1.48.0\n"), true,
		},
		{"port tidies out a direct requirement", port, moved(direct, ""), true},
		{
			"port tidies an indirect requirement", port,
			moved("sigs.k8s.io/yaml v1.6.0 // indirect", "sigs.k8s.io/yaml v1.6.1 // indirect"), true,
		},
		{"replaces drops a workspace replace", replaces, dropped, true},
		{"replaces moves a held version", replaces, version, false},
		{"port drops a workspace replace", port, dropped, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := tree.Diff{
				From: tree.Files{"go.mod": before}, To: tree.Files{"go.mod": c.after},
			}

			err := goModDeclarations.Check(t.Context(), c.generator, cs)
			if (err == nil) != c.ok {
				t.Errorf("Check = %v, want ok %v", err, c.ok)
			}
		})
	}
}

// netPath is the module whose versions TestGoRequiresOrder orders.
const netPath = "golang.org/x/net"

// GoRequires orders a requirement's versions as semantic versions, not as
// strings, and refuses one that is no semantic version.
func TestGoRequiresOrder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v0.9.0", "v0.10.0", -1},
		{"v0.64.0", "v0.63.0", 1},
		{"v0.0.0-20260101000000-0123456789ab", "v0.1.0", -1},
		{"v1.2.3", "v1.2.3", 0},
	} {
		got, err := GoRequires().Order(netPath, c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("Order(%s, %s) = %d, %v, want %d", c.a, c.b, got, err, c.want)
		}
	}

	if _, err := GoRequires().Order(netPath, "v0.64.0", "latest"); err == nil {
		t.Error("Order of a version that is no semantic version succeeded")
	}
}
