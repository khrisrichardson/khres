// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// The modules of TestEdits's workspaces: a flag CLI's and a Cobra CLI's of one
// project, and the module that writes them.
const (
	project  = "modules/example/widget"
	flagDir  = project + "/cmd/lint"
	cobraDir = project + "/cmd/widget"
	ownDir   = Own
)

// target is what the modules of the tests are written for.
var target = SDK{Go: goVersion, Version: sdkVersion}

// recorded returns the tool.yaml of the module named name of project, of
// framework.
func recorded(t *testing.T, name, framework string) string {
	t.Helper()

	m := renderable(t, framework, false, record.InstallWolfi)

	out, err := record.Marshal(RecordOf(m, "cmd/"+name, "", true))
	if err != nil {
		t.Fatal(err)
	}

	return record.Header + out
}

// started returns files with what a module at each of dirs starts from, and
// project's README, so none is new.
func started(files tree.Files, dirs ...string) tree.Files {
	files[project+"/README.md"] = "# ours\n"

	for _, dir := range dirs {
		files[path.Join(dir, "dagger-module.toml")] = "name = \"x\"\n"
		files[path.Join(dir, "go.mod")] = "module x\n"
	}

	return files
}

// untidied returns a Tidy that fails t, when a module that has a go.mod is tidied.
func untidied(t *testing.T) Tidy {
	t.Helper()

	return func(_ context.Context, _ tree.Edits, dir, _ string) (tree.Edits, error) {
		t.Errorf("%s has a go.mod, and was tidied", dir)

		return nil, nil
	}
}

// changes returns the edits as "write <path>" and "remove <path>", sorted, and
// what each writes, by path.
func changes(edits tree.Edits) (named []string, contents map[string]string) {
	contents = map[string]string{}

	for _, e := range edits {
		if e.Removed {
			named = append(named, "remove "+e.Path)

			continue
		}

		named = append(named, "write "+e.Path)
		contents[e.Path] = e.Contents
	}

	slices.Sort(named)

	return named, contents
}

// Edits writes what the templates own of each module, and removes what its
// framework does not have; it leaves what a module started from alone.
func TestEdits(t *testing.T) {
	files := started(tree.Files{
		flagDir + "/tool.yaml":  recorded(t, "lint", record.Flag),
		cobraDir + "/tool.yaml": recorded(t, "widget", record.Cobra),
		// Another tool's file of a record's name is left alone.
		"charts/a/tool.yaml": "name: a\n",
	}, flagDir, cobraDir)

	edits, err := Edits(t.Context(), files, target, ownDir, untidied(t))
	if err != nil {
		t.Fatal(err)
	}

	if err := edits.Valid(); err != nil {
		t.Error(err)
	}

	got, contents := changes(edits)

	want := []string{
		"remove " + flagDir + "/bindings.go", "remove " + flagDir + "/command.go",
		"remove " + flagDir + "/commands.gen.go", "remove " + cobraDir + "/version.json",
		"write " + flagDir + "/.gitattributes", "write " + flagDir + "/.gitignore",
		"write " + flagDir + "/main.go", "write " + flagDir + "/tool.yaml",
		"write " + cobraDir + "/.gitattributes", "write " + cobraDir + "/.gitignore",
		"write " + cobraDir + "/bindings.go", "write " + cobraDir + "/command.go",
		"write " + cobraDir + "/main.go", "write " + cobraDir + "/tool.yaml",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Edits = %q, want %q", got, want)
	}

	for _, dir := range []string{flagDir, cobraDir} {
		if file := dir + "/tool.yaml"; contents[file] != files[file] {
			t.Errorf("%s changed:\n%s\nwant\n%s", file, contents[file], files[file])
		}

		// A person writes the record, so a merge must not drop what they wrote.
		if got := contents[dir+"/.gitattributes"]; strings.Contains(got, "/tool.yaml") {
			t.Errorf("%s/.gitattributes marks tool.yaml generated:\n%s", dir, got)
		}
	}
}

// Two new modules of one project get what they start from: each a
// dagger-module.toml, and the go.mod and go.sum tidying leaves with the edits so
// far made, and the project one README, which names this module.
func TestEditsNew(t *testing.T) {
	files := tree.Files{
		flagDir + "/tool.yaml":  recorded(t, "lint", record.Flag),
		cobraDir + "/tool.yaml": recorded(t, "widget", record.Cobra),
	}

	var tidied []string

	edits, err := Edits(t.Context(), files, target, ownDir,
		func(_ context.Context, edits tree.Edits, dir, mod string) (tree.Edits, error) {
			tidied = append(tidied, dir)

			if !strings.Contains(mod, "go "+target.Go) || !strings.Contains(mod, target.Version) {
				t.Errorf("%s starts from a go.mod for another SDK:\n%s", dir, mod)
			}

			if _, contents := changes(edits); contents[dir+"/main.go"] == "" {
				t.Errorf("%s was tidied without its main.go", dir)
			}

			return tree.Edits{
				tree.Write(dir+"/go.mod", "tidied\n"), tree.Write(dir+"/go.sum", "sums\n"),
			}, nil
		})
	if err != nil {
		t.Fatal(err)
	}

	if err := edits.Valid(); err != nil {
		t.Error(err)
	}

	if want := []string{flagDir, cobraDir}; !slices.Equal(tidied, want) {
		t.Errorf("tidied %q, want %q", tidied, want)
	}

	_, contents := changes(edits)
	for _, dir := range tidied {
		if contents[dir+"/go.mod"] != "tidied\n" || contents[dir+"/go.sum"] != "sums\n" ||
			!strings.Contains(contents[dir+"/dagger-module.toml"], path.Base(dir)) {
			t.Errorf("%s does not start from its manifest, go.mod and go.sum: %q", dir, contents)
		}
	}

	const writer = "](../../../.dagger/modules/generate)"
	if readme := contents[project+"/README.md"]; !strings.Contains(readme, writer) {
		t.Errorf("the project's README does not link to its writer, %s:\n%s", writer, readme)
	}
}

// Edits fails on a record it cannot read, on one of a module that belongs
// elsewhere, and when tidying fails.
func TestEditsFails(t *testing.T) {
	broken := errors.New("tidy broke")
	tidy := func(context.Context, tree.Edits, string, string) (tree.Edits, error) {
		return nil, broken
	}

	for name, c := range map[string]struct {
		files tree.Files
		want  string
	}{
		"an unknown field": {
			tree.Files{flagDir + "/tool.yaml": record.Header + "other: 1\n"}, flagDir + "/tool.yaml",
		},
		"misplaced": {
			tree.Files{flagDir + "/tool.yaml": recorded(t, "widget", record.Flag)},
			"belongs in " + cobraDir,
		},
		"tidying fails": {
			tree.Files{flagDir + "/tool.yaml": recorded(t, "lint", record.Flag)}, broken.Error(),
		},
	} {
		edits, err := Edits(t.Context(), c.files, target, ownDir, tidy)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Edits = %v, %v, want an error that says %q", name, edits, err, c.want)
		}
	}
}

// A module's .gitattributes names each file Tools writes, from the module's
// root, in order, and nothing else.
func TestAttributes(t *testing.T) {
	got := attributes([]string{"main.go", ".gitignore"})

	const want = "# generate/tools writes these files, from its templates and\n" +
		"# tool.yaml; its stale check fails when one drifts. Edit the templates.\n" +
		"/.gitignore " + generatedAttribute + " " + mergeAttribute + "\n" +
		"/main.go " + generatedAttribute + " " + mergeAttribute + "\n"
	if got != want {
		t.Errorf("attributes = %q, want %q", got, want)
	}
}
