// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/pkg/project"
)

// The files of the tests' workspaces: o/fn, a KRM function whose README holds
// every section it can fill, o/lib, a library whose README holds none, and
// o/none, a module with no README.
const (
	config  = "[modules.none]\nsource = \"./modules/o/none/cmd/none\"\n"
	running = "<!-- BEGIN running -->\n<!-- END running -->\n"

	functionDir    = "modules/o/fn"
	functionReadme = functionDir + "/README.md"
	libraryReadme  = "modules/o/lib/README.md"
	moduleDir      = "modules/o/none"
)

func workspace() tree.Files {
	return tree.Files{
		"dagger.toml":           config,
		functionReadme:          running,
		functionDir + "/go.mod": "module example.com/fn\n",
		functionDir + "/cmd/fn/main.go": "package main\n\n" +
			"import _ \"sigs.k8s.io/kustomize/kyaml/fn/framework\"\n",
		libraryReadme:                   "# lib\n",
		"modules/o/lib/pkg/lib/lib.go":  "package lib\n",
		moduleDir + "/cmd/none/main.go": "package main\n",
		"docs/README.md":                "not a project\n",
	}
}

// Lacking judges each project, and finds the README one lacks and the sections
// another's lacks: of those its modules, its KRM function and its library fill.
func TestLacking(t *testing.T) {
	files := workspace()

	judged, found, err := Lacking(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{functionDir, "modules/o/lib", moduleDir}; !slices.Equal(
		judged, want) {
		t.Errorf("judged %q, want %q", judged, want)
	}

	if at := places(found); !slices.Equal(at, []string{
		libraryReadme + " readme-lacks-section library", moduleDir + " readme-missing",
	}) {
		t.Errorf("found %q", at)
	}

	files[functionReadme] = "# fn\n"
	files[libraryReadme] = "<!-- BEGIN library -->\n<!-- END library -->\n"
	files[moduleDir+"/README.md"] = "# none\n"

	_, found, err = Lacking(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if at := places(found); !slices.Equal(at, []string{
		functionReadme + " readme-lacks-section running",
		moduleDir + "/README.md readme-lacks-section modules",
		moduleDir + "/README.md readme-lacks-section running",
	}) {
		t.Errorf("found %q", at)
	}
}

// places returns where each of found is, its rule, and the section it names, if
// any.
func places(found []checks.Finding) []string {
	at := make([]string, 0, len(found))

	for _, f := range found {
		place := f.URI + " " + f.Rule
		if section, _, ok := strings.Cut(strings.TrimPrefix(f.Message, "no "), " section;"); ok {
			place += " " + section
		}

		at = append(at, place)
	}

	return at
}

// Lacking cannot judge a workspace whose dagger.toml is missing or unreadable.
func TestLackingFails(t *testing.T) {
	for want, change := range map[string]func(tree.Files){
		"read dagger.toml": func(files tree.Files) { delete(files, "dagger.toml") },
		"dagger.toml":      func(files tree.Files) { files["dagger.toml"] = "[" },
	} {
		files := workspace()
		change(files)

		if _, found, err := Lacking(t.Context(), files); err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("Lacking = %v, %v, want an error that says %q", found, err, want)
		}
	}
}

func TestMissingSections(t *testing.T) {
	const file = "modules/o/r/README.md"

	readme := "# o/r\n\n<!-- BEGIN modules -->\n<!-- END modules -->\n\n<!-- BEGIN running -->\n"

	got := missingSections(file, readme, []string{project.ModulesSection, project.RunningSection})
	want := []checks.Finding{{
		URI: file, Rule: "readme-lacks-section",
		Message: "no running section; add <!-- BEGIN running --> and <!-- END running --> where it goes",
	}}

	if !slices.Equal(got, want) {
		t.Errorf("missingSections() = %q, want %q", got, want)
	}
}
