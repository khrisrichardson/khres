// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tool

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/generate/tools"
)

// The project the branch Transformer tests write to, the file its Transformers go in
// when it has none, and a git Transformer of another repository, as a project that
// already pins one would declare it.
const (
	branchProject    = "modules/example/widget"
	transformersFile = "transformers.yaml"
	otherGit         = "apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\n" +
		"metadata:\n  name: https://github.com/example/other.git\n"
)

// branchTransformer returns widget's branch Transformer, as Tool renders it.
func branchTransformer(t *testing.T) string {
	t.Helper()

	contents, err := tools.Render("branch-transformer.yaml.tmpl", &tools.Tool{
		Repo: "https://github.com/example/widget", Ref: mainBranch, Branch: mainBranch,
	})
	if err != nil {
		t.Fatal(err)
	}

	return contents
}

// The branch Transformer goes in the project's one file of Transformers of
// its apiVersion and kind, wherever the project keeps it, and only where the
// project has none, in the file its caller supplies; a file at a familiar path
// that holds another kind is no file of Transformers.
func TestBranchTransformerFile(t *testing.T) {
	contents := branchTransformer(t)
	configMap := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: other\n"
	// The git API's document of another kind, and another API's Transformer.
	otherKind := "apiVersion: git.git.khres.dev/v1alpha1\nkind: Other\nmetadata:\n  name: k\n"
	otherAPI := "apiVersion: cli.cli.khres.dev/v1alpha1\nkind: Transformer\n" +
		"metadata:\n  name: a\n"

	for _, c := range []struct {
		name, file, target, existing string
		source                       tree.Files
	}{
		{
			name: "found in a nonstandard directory", file: "unused.yaml",
			source: tree.Files{
				branchProject + "/pins/branches.yml": otherGit,
				"modules/example/other/pins.yaml":    configMap,
			},
			target: branchProject + "/pins/branches.yml", existing: otherGit,
		},
		{
			name: "another kind at the old path", file: transformersFile,
			source: tree.Files{
				branchProject + "/krm/transformers/khres.dev/git/git/resources.yaml": configMap +
					"---\n" + otherKind + "---\n" + otherAPI,
			},
			target: branchProject + "/" + transformersFile,
		},
		{
			name: "none, written where the caller says", file: "krm/git.yaml",
			source: tree.Files{"modules/example/other/transformers.yaml": otherGit},
			target: branchProject + "/krm/git.yaml",
		},
	} {
		target, existing, err := branchTransformerFile(
			t.Context(), c.source, branchProject, contents, c.file)
		if err != nil || target != c.target || existing != c.existing {
			t.Errorf("%s: got %q, %q, %v; want %q, %q", c.name, target, existing, err,
				c.target, c.existing)
		}
	}
}

// What cannot say where the branch Transformer goes fails rather than
// guessing.
func TestBranchTransformerFileRefuses(t *testing.T) {
	contents := branchTransformer(t)

	for _, c := range []struct {
		name, file string
		source     tree.Files
	}{
		{name: "none, and no file supplied", source: tree.Files{}},
		{name: "a file outside the project", file: "../elsewhere.yaml", source: tree.Files{}},
		{name: "a file not YAML", file: "transformers.txt", source: tree.Files{}},
		{
			name: "two files of the kind in the project", file: "unused.yaml",
			source: tree.Files{
				branchProject + "/a.yaml": otherGit, branchProject + "/b/c.yaml": otherGit,
			},
		},
		{
			name: "already declared elsewhere", file: transformersFile,
			source: tree.Files{"modules/example/other/branches.yaml": contents},
		},
	} {
		if target, _, err := branchTransformerFile(
			t.Context(), c.source, branchProject, contents, c.file); err == nil {
			t.Errorf("%s: got %q; want an error", c.name, target)
		}
	}
}

// A branch Transformer joins a project's Git Transformers as a document of its
// own, unless one of the same name is already declared.
func TestWithDocument(t *testing.T) {
	const existing = "kind: Transformer\nmetadata:\n  name: a\n"

	got, err := withDocument(existing, "b", "kind: Transformer\nmetadata:\n  name: b\n")
	if want := existing + "---\nkind: Transformer\nmetadata:\n  name: b\n"; err != nil || got != want {
		t.Errorf("withDocument = %q, %v, want %q", got, err, want)
	}

	if _, err := withDocument(existing, "a", "kind: Transformer\n"); err == nil {
		t.Error("withDocument added a second Transformer of a")
	}
}
