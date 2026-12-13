// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"slices"
	"testing"
)

// TestPlace checks each area a path can lie in, a pin transformer told from a
// transform module, incidental paths and docs read only when nothing else
// changed, and the project most paths of the area lie in.
func TestPlace(t *testing.T) {
	const gitGit = "git/git"

	l := Layout{PinTransformers: []string{gitGit}}
	for _, c := range []struct {
		paths         []string
		area, project string
	}{
		{[]string{"toolchains/git/git/cmd/transform/main.go"}, PinTransformers, gitGit},
		{[]string{"toolchains/git/git/api/v1alpha1/types.go"}, PinTransformers, gitGit},
		{[]string{"toolchains/siderolabs/talos/cmd/transform/port.go"}, Generators, "siderolabs/talos"},
		{[]string{"toolchains/dagger/dagger/cmd/dagger-generate/main.go"}, Writers, "dagger/dagger"},
		{[]string{"toolchains/siderolabs/conform/cmd/validate/main.go"}, Checks, "siderolabs/conform"},
		{[]string{"toolchains/siderolabs/omni/cmd/omni/main.go"}, Toolchains, "siderolabs/omni"},
		{[]string{"toolchains/dagger/dagger/pkg/workspace/files.go"}, Libraries, "dagger/dagger"},
		{[]string{".dagger/modules/transform/reconcile.go"}, Generators, ""},
		{[]string{".github/workflows/check.yaml"}, CI, ""},
		{[]string{"clusters/dev/cluster.yaml"}, Clusters, "dev"},
		{[]string{"docs/decisions/0001-x.md"}, Docs, ""},
		{[]string{"toolchains/git/git/README.md"}, Docs, gitGit},
		{[]string{"dagger.toml"}, Workspace, ""},
		{nil, Workspace, ""},
		{[]string{
			"toolchains/a/b/pkg/x/x_test.go", "toolchains/a/b/pkg/y/y_test.go",
			"toolchains/a/b/README.md", "toolchains/c/d/cmd/validate/main.go",
		}, Checks, "c/d"},
		{[]string{"toolchains/a/b/pkg/x/x_test.go", "README.md"}, Docs, ""},
		{[]string{
			"toolchains/a/b/cmd/b/go.sum", "toolchains/a/b/cmd/b/dagger.gen.go",
		}, Toolchains, "a/b"},
		{[]string{
			"toolchains/a/b/pkg/x.go", "toolchains/c/d/pkg/x.go", "toolchains/c/d/pkg/y.go",
		}, Libraries, "c/d"},
	} {
		area, project := l.Place(c.paths)
		if area != c.area || project != c.project {
			t.Errorf("Place(%v) = %q, %q, want %q, %q", c.paths, area, project, c.area, c.project)
		}
	}
}

// TestContributors checks that authors and co-authors are counted once per
// commit each, the most frequent first, a tie broken by name.
func TestContributors(t *testing.T) {
	got := Contributors([]Commit{
		{
			Author:  "B",
			Message: "x\n\nCo-authored-by: A <a@example.com>\nco-authored-by: C <c@example.com>",
		},
		{Author: "C"},
		{Author: ""},
	})

	want := []string{"C", "A", "B"}
	if !slices.Equal(got, want) {
		t.Errorf("Contributors = %v, want %v", got, want)
	}
}
