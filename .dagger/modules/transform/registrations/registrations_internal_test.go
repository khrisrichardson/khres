// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registrations

import (
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	pinsregistry "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
)

// engineModule is the engine's Go module, whose registries and readers the
// fixtures call.
const engineModule = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine"

const (
	// engineDir is the engine module's directory in the fixtures.
	engineDir = "modules/khrisrichardson/khres/engine/"
	// mainPackage is a Dagger module's main package that reads nothing.
	mainPackage = "package main\n"
	// readsDeclarations is a Dagger module's main package that reads the
	// declarations, through the engine's planner.
	readsDeclarations = mainPackage +
		"\nimport \"" + engineModule + "/reconcile\"\n\nvar _ = reconcile.Plan\n"
	// planRegistrations is the registrations file of the fixture's reader.
	planRegistrations = ".dagger/modules/plan/" + File
)

// registrationsTree is a workspace with the engine, a library package that
// registers a stand-in, one that only uses it, and a consumer's Dagger module
// that reads the declarations through a package it imports.
func registrationsTree() tree.Files {
	return tree.Files{
		engineDir + "go.mod":                 "module " + engineModule + "\n",
		engineDir + "discovery/discovery.go": "package discovery\n\nfunc Register(any) {}\n",
		engineDir + "ownership/declarations/declarations.go": "package declarations\n\n" +
			"func Generators() {}\n",
		engineDir + "reconcile/reconcile.go": `package reconcile

import "` + engineModule + `/ownership/declarations"

func Plan() { declarations.Generators() }
`,
		"modules/example/tool/pkg/go.mod": "module example.com/tool/pkg\n",
		"modules/example/tool/pkg/thing/thing.go": `package thing

import "` + engineModule + `/discovery"

func init() { discovery.Register(nil) }
`,
		"modules/example/tool/pkg/user/user.go": `package user

import "` + engineModule + `/discovery"

func Use() { discovery.Register(nil) }
`,
		"modules/example/tool/cmd/tool/go.mod":             "module dagger/tool\n",
		"modules/example/tool/cmd/tool/dagger-module.toml": "name = \"tool\"\n",
		"modules/example/tool/cmd/tool/main.go":            mainPackage,
		".dagger/modules/plan/go.mod":                      "module dagger/plan\n",
		".dagger/modules/plan/dagger-module.toml":          "name = \"plan\"\n",
		".dagger/modules/plan/main.go":                     readsDeclarations,
		".dagger/modules/other/go.mod":                     "module dagger/other\n",
		".dagger/modules/other/dagger-module.toml":         "name = \"other\"\n",
		".dagger/modules/other/main.go":                    mainPackage,
	}
}

func TestRegistrations(t *testing.T) {
	got, err := registrations(t.Context(), registrationsTree())
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{planRegistrations}; !slices.Equal(slices.Sorted(maps.Keys(got)), want) {
		t.Fatalf("registrations wrote %v, want %v", slices.Sorted(maps.Keys(got)), want)
	}

	file := got[planRegistrations]
	if !strings.Contains(file, "\t_ \"example.com/tool/pkg/thing\"\n") {
		t.Errorf("the registrations file imports no registrant:\n%s", file)
	}

	if strings.Contains(file, "example.com/tool/pkg/user") {
		t.Errorf("the registrations file imports a package that only calls the registry:\n%s", file)
	}
}

func TestRegistrationsFindsANewRegistrant(t *testing.T) {
	files := registrationsTree()
	files["modules/example/tool/pkg/more/more.go"] = `package more

import "` + engineModule + `/discovery"

func init() { discovery.Register(nil) }
`

	got, err := registrations(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if file := got[planRegistrations]; !strings.Contains(file, "example.com/tool/pkg/more") {
		t.Errorf("a new registrant is not imported:\n%s", file)
	}
}

// A module that others load may read the declarations while each package that registers with
// the engine is a project's, which they get with it, and not once one is the workspace's own.
func TestRegistrationsOfALibraryReader(t *testing.T) {
	const reader = "modules/example/tool/cmd/tool"

	files := registrationsTree()
	files[path.Join(reader, "main.go")] = readsDeclarations

	got, err := registrations(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	file := got[path.Join(reader, File)]
	if !strings.Contains(file, "example.com/tool/pkg/thing") || file != got[planRegistrations] {
		t.Errorf("the library module's registrations are %q; want those of every reader", file)
	}

	ownRegistrant(files)

	_, err = registrations(t.Context(), files)
	if err == nil || !strings.Contains(err.Error(), reader) ||
		!strings.Contains(err.Error(), "example.com/own/thing") {
		t.Errorf("registrations = %v; want a refusal naming %s and the workspace's package", err, reader)
	}
}

// ownRegistrant adds to files a package of the workspace's own that registers with the engine.
func ownRegistrant(files tree.Files) {
	files[".dagger/pkg/go.mod"] = "module example.com/own\n"
	files[".dagger/pkg/thing/thing.go"] = files["modules/example/tool/pkg/thing/thing.go"]
}

// lookupsTree is registrationsTree with a registry of lookups, packages that
// register one, and a Dagger module, other, that asks them.
func lookupsTree() tree.Files {
	registry := reflect.TypeFor[pinsapply.ReleaseFile]().PkgPath()
	files := registrationsTree()

	files["modules/khrisrichardson/khres/pkg/go.mod"] = "module " +
		strings.TrimSuffix(registry, "/pins/apply") + "\n"
	files["modules/khrisrichardson/khres/pkg/pins/apply/apply.go"] = "package apply\n\n" +
		"func RegisterReleaseFiles(any) {}\n\nfunc ReleaseFiles() {}\n\n" +
		"func RegisterVersions(any) {}\n"
	files["modules/example/tool/pkg/files/files.go"] = "package files\n\nimport \"" + registry +
		"\"\n\nfunc init() { apply.RegisterReleaseFiles(nil) }\n"
	files["modules/example/tool/pkg/versions/versions.go"] = "package versions\n\nimport \"" +
		registry + "\"\n\nfunc init() { apply.RegisterVersions(nil) }\n"
	files["modules/khrisrichardson/khres/pkg/pins/registry/registry.go"] = "package registry\n\n" +
		"func Register(any) {}\n"
	files["modules/example/tool/pkg/kind/kind.go"] = "package kind\n\nimport \"" +
		reflect.TypeFor[pinsregistry.Kind]().PkgPath() +
		"\"\n\nfunc init() { registry.Register(nil) }\n"
	files[".dagger/modules/other/main.go"] = mainPackage + "\nimport \"" + registry +
		"\"\n\nfunc ask() { apply.ReleaseFiles() }\n"

	return files
}

// What looks up a pin reaches the module that asks, and not one that only reads
// the declarations, whose list has the rest.
func TestRegistrationsPairsLookups(t *testing.T) {
	files := lookupsTree()

	got, err := registrations(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	lookups := path.Join(".dagger/modules/other", LookupsFile)
	if want := []string{lookups, planRegistrations}; !slices.Equal(
		slices.Sorted(maps.Keys(got)), want) {
		t.Fatalf("registrations wrote %v, want %v", slices.Sorted(maps.Keys(got)), want)
	}

	const thing, asked = `_ "example.com/tool/pkg/thing"`, `_ "example.com/tool/pkg/files"`

	if file := got[lookups]; !strings.Contains(file, asked) ||
		!strings.Contains(file, `_ "example.com/tool/pkg/versions"`) ||
		!strings.Contains(file, `_ "example.com/tool/pkg/kind"`) || strings.Contains(file, thing) {
		t.Errorf("the lookups file does not import the lookups alone:\n%s", file)
	}

	if file := got[planRegistrations]; strings.Contains(file, asked) ||
		!strings.Contains(file, thing) {
		t.Errorf("the registrations file does not import the engine's alone:\n%s", file)
	}
}

// A module that others load may ask the lookups while each of them is a project's package,
// which they get with it, and not once one is the workspace's own.
func TestRegistrationsOfALibraryLookups(t *testing.T) {
	const reader = "modules/example/tool/cmd/tool"

	files := lookupsTree()
	asks := files[".dagger/modules/other/main.go"]
	files[path.Join(reader, "main.go")] = asks

	got, err := registrations(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	file := got[path.Join(reader, LookupsFile)]
	if !strings.Contains(file, "example.com/tool/pkg/files") {
		t.Errorf("the library module's lookups are %q; want the project's", file)
	}

	files[".dagger/pkg/go.mod"] = "module example.com/own\n"
	files[".dagger/pkg/files/files.go"] = files["modules/example/tool/pkg/files/files.go"]

	_, err = registrations(t.Context(), files)
	if err == nil || !strings.Contains(err.Error(), reader) ||
		!strings.Contains(err.Error(), "example.com/own/files") {
		t.Errorf("registrations = %v; want a refusal naming %s and the workspace's package", err, reader)
	}
}

// Edits writes each reader its registry's file, and removes the file of a
// registry a module no longer reads.
func TestEdits(t *testing.T) {
	const plan, other = ".dagger/modules/plan/", ".dagger/modules/other/"

	files := lookupsTree()

	for _, dir := range []string{plan, other} {
		for _, u := range uses {
			files[dir+u.file] = mainPackage
		}
	}

	edits, err := Edits(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if err := edits.Valid(); err != nil {
		t.Error(err)
	}

	var written, removed []string

	for _, e := range edits {
		if e.Removed {
			removed = append(removed, e.Path)

			continue
		}

		written = append(written, e.Path)

		if !strings.HasPrefix(e.Contents, "// Code generated by transform/registrations.") {
			t.Errorf("%s is not written again:\n%s", e.Path, e.Contents)
		}
	}

	if want := []string{other + LookupsFile, plan + File}; !slices.Equal(written, want) {
		t.Errorf("written = %v, want %v", written, want)
	}

	want := []string{
		other + AdvisorySourcesFile, other + File, plan + AdvisorySourcesFile, plan + LookupsFile,
	}
	if !slices.Equal(removed, want) {
		t.Errorf("removed = %v, want %v", removed, want)
	}
}

// Edits fails, and writes nothing, for a library module that reads a registry.
func TestEditsFails(t *testing.T) {
	files := registrationsTree()
	files["modules/example/tool/cmd/tool/main.go"] = readsDeclarations
	ownRegistrant(files)

	if edits, err := Edits(t.Context(), files); err == nil {
		t.Errorf("Edits = %v, want an error", edits)
	}
}
