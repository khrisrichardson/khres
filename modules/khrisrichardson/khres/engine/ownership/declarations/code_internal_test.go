// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// mainGo is a Go file of a main package.
const mainGo = "package main\n"

//nolint:gochecknoinits // the tests register the Discovery of embeds once, as its owner would
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: embeds,
		From:     model.YAMLFiles,
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			files, err := source.Matching(ctx, model.YAMLFiles)

			return tree.EachExactly(files), err
		},
	})
}

const (
	// goName is the name of the Go SDK.
	goName = "go"
	// ownGo are the Go files of a module's directory, and sharedGo those of a
	// package outside it.
	ownGo    = "*.go"
	sharedGo = "pkg/a/*.go"
)

// withBuiltins registers registered until t ends, in place of what is.
func withBuiltins(t *testing.T, registered map[string]SDK) {
	t.Helper()

	before := builtins
	builtins = registered

	t.Cleanup(func() { builtins = before })
}

// A module's code is what the registered SDK says it is built from in its
// directory, with its manifests, the files a stand-in among those finds in its
// directory, and what its manifest includes, joined to the workspace's root.
func TestCode(t *testing.T) {
	withBuiltins(t, registered)

	const env = "name: env\n"

	source := tree.Files{
		xDir + "/" + manifest: `name = "x"
include = ["../../pkg/a/*.go", "../../pkg/go.mod", "!../../**/*_test.go", "**/*_test.go"]
`,
		xDir + "/main.go":  mainGo,
		xDir + "/env.yaml": env,
		"cmd/xy/env.yaml":  env,
		"cmd/env.yaml":     env,
	}

	got, err := codeOf(t.Context(), source, []string{xDir})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"cmd/x/**/*.go", "cmd/x/**/go.mod", "cmd/x/**/go.sum", "cmd/x/**/dagger-module.toml",
		"cmd/x/env.yaml", sharedGo, "pkg/go.mod", "cmd/x/**/*_test.go",
	}
	if !slices.Equal(got[xDir], want) {
		t.Errorf("codeOf = %q, want %q", got[xDir], want)
	}
}

// The code of a module in a directory whose path means another as a pattern is
// what is there, and nothing of the other: what a stand-in finds and its
// manifest includes too.
func TestCodeNamedAsPatterns(t *testing.T) {
	withBuiltins(t, registered)

	const dir = "cmd/[ab]"

	source := tree.Files{
		dir + "/" + manifest: "name = \"x\"\ninclude = [\"data/*.txt\"]\n",
		dir + "/main.go":     mainGo, dir + "/env.yaml": "", dir + "/data/a.txt": "",
		"cmd/a/main.go": mainGo, "cmd/a/env.yaml": "", "cmd/a/data/a.txt": "",
	}

	got, err := codeOf(t.Context(), source, []string{dir})
	if err != nil {
		t.Fatal(err)
	}

	read, err := source.Matching(t.Context(), got[dir])
	if want := []string{
		dir + "/" + manifest, dir + "/data/a.txt", dir + "/env.yaml", dir + "/main.go",
	}; err != nil || !slices.Equal(read, want) {
		t.Errorf("the code is %q, %v; want %q", read, err, want)
	}
}

// A check's code is that of its module, and of each module it uses as a client,
// directly or through another, once each and though two use each other; not of
// one it does not use. A client from another repository is its pin. A
// generator's own code, and what a module's SDK code is generated from, leave
// its clients out, and its clients' code leaves out its own.
func TestCheckCode(t *testing.T) {
	withBuiltins(t, map[string]SDK{goName: {Generator: goSDK, Code: []string{ownGo}}})

	source := tree.Files{model.Config: `[modules.check]
source = "cmd/check"
[modules.service]
source = "cmd/service"
[modules.registry]
source = "cmd/registry"
[modules.other]
source = "cmd/other"
[sdks.go]
module = "go-sdk"
[sdks.go.scopes."cmd/check"]
clients = ["./cmd/service", "./cmd/registry"]
[sdks.go.scopes."cmd/service"]
clients = ["./cmd/registry"]
[sdks.go.scopes."cmd/registry"]
clients = ["./cmd/service", "github.com/example/remote"]
`}
	for _, m := range []string{"check", "service", "registry", "other"} {
		source["cmd/"+m+"/"+manifest] = "name = \"" + m + "\"\ninclude = [\"../../pkg/" + m + ".go\"]\n"
	}

	const name = "check/starts"

	got, err := CheckCode(t.Context(), source, []string{name})
	if err != nil {
		t.Fatal(err)
	}

	want := make([]string, 0, 10)
	for _, m := range []string{"check", "service", "registry"} {
		want = append(want, "cmd/"+m+"/*.go", "cmd/"+m+"/**/"+manifest, "pkg/"+m+".go")
	}

	want = append(want, model.Config)
	if !slices.Equal(got[name], want) {
		t.Errorf("CheckCode = %q, want %q", got[name], want)
	}

	generator, err := Code(t.Context(), source, []string{name})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(generator[name], want[:3]) {
		t.Errorf("Code = %q, want %q", generator[name], want[:3])
	}

	clients, err := ClientCode(t.Context(), source, []string{name})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(clients[name], want[3:]) {
		t.Errorf("ClientCode = %q, want %q", clients[name], want[3:])
	}

	own, err := ModuleCode(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(own["cmd/check"], want[:3]) {
		t.Errorf("ModuleCode = %q, want %q", own["cmd/check"], want[:3])
	}
}

// What a module is built from may name only stand-ins a package this process
// imports registers.
func TestCodeUnregistered(t *testing.T) {
	const unregistered = "test:unregistered"

	withBuiltins(t, map[string]SDK{goName: {Generator: goSDK, Code: []string{unregistered}}})

	source := tree.Files{xDir + "/" + manifest: `name = "x"`}

	_, err := codeOf(t.Context(), source, []string{xDir})
	if err == nil || !strings.HasPrefix(err.Error(), unregistered+": ") {
		t.Errorf("codeOf = %v, want an error naming %s", err, unregistered)
	}
}

// A module is built from what its SDK finds outside its directory too, given
// the directory of its entrypoint, and an SDK that cannot tell fails.
func TestCodeOutside(t *testing.T) {
	var asked []string

	find := func(_ context.Context, _ tree.Tree, dir, entrypoint string) ([]string, error) {
		asked = append(asked, dir, entrypoint)

		return []string{sharedGo}, nil
	}
	withBuiltins(t, map[string]SDK{
		goName: {Generator: goSDK, Code: []string{ownGo}, Outside: find},
	})

	source := tree.Files{xDir + "/" + manifest: "[entrypoint]\nsource = \"entry\"\n"}

	got, err := codeOf(t.Context(), source, []string{xDir})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{xDir + "/" + ownGo, xDir + "/**/" + manifest, sharedGo}
	if !slices.Equal(got[xDir], want) {
		t.Errorf("codeOf = %q, want %q", got[xDir], want)
	}

	if want := []string{xDir, xDir + "/entry"}; !slices.Equal(asked, want) {
		t.Errorf("Outside took %q, want %q", asked, want)
	}

	builtins[goName] = SDK{Code: []string{ownGo}, Outside: func(
		context.Context, tree.Tree, string, string,
	) ([]string, error) {
		return nil, errors.New("cannot tell")
	}}

	if _, err := codeOf(t.Context(), source, []string{xDir}); err == nil {
		t.Error("codeOf took no answer for nothing outside")
	}
}

// A manifest may include nothing outside the workspace.
func TestIncludedRefuses(t *testing.T) {
	if _, err := Included(xDir, `include = ["../../../a"]`); err == nil {
		t.Error("included took a file outside the workspace")
	}

	if _, err := Included(xDir, `include = [`); err == nil {
		t.Error("included parsed a malformed manifest")
	}
}

// A module's entrypoint is where its manifest says, and a module with none
// names none; a malformed manifest fails.
func TestEntrypoint(t *testing.T) {
	got, err := entrypoint(xDir, `name = "x"

[entrypoint]
kind = "dang"
source = "./internal/dagger/entrypoint"
`)
	if err != nil {
		t.Fatal(err)
	}

	if want := "cmd/x/internal/dagger/entrypoint"; got != want {
		t.Errorf("entrypoint = %q, want %q", got, want)
	}

	if got, err := entrypoint(xDir, `name = "x"`); err != nil || got != "" {
		t.Errorf("entrypoint of none = %q, %v", got, err)
	}

	if _, err := entrypoint(xDir, `[entrypoint`); err == nil {
		t.Error("entrypoint parsed a malformed manifest")
	}
}

// The entrypoints of a tree are every file of each module's own.
func TestEntrypoints(t *testing.T) {
	got, err := Entrypoints(t.Context(), tree.Files{
		xDir + "/" + manifest:  "[entrypoint]\nsource = \"entry\"\n",
		"cmd/none/" + manifest: `name = "none"`,
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{xDir + "/entry/**"}; !slices.Equal(got, want) {
		t.Errorf("Entrypoints = %q, want %q", got, want)
	}
}
