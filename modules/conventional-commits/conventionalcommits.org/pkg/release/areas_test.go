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
		{[]string{"modules/git/git/cmd/transform/main.go"}, PinTransformers, gitGit},
		{[]string{"modules/git/git/api/v1alpha1/types.go"}, PinTransformers, gitGit},
		{[]string{"modules/siderolabs/talos/cmd/transform/port.go"}, Generators, "siderolabs/talos"},
		{[]string{"modules/dagger/dagger/cmd/dagger-generate/main.go"}, Writers, "dagger/dagger"},
		{[]string{"modules/siderolabs/conform/cmd/validate/main.go"}, Checks, "siderolabs/conform"},
		{[]string{"modules/siderolabs/omni/cmd/omni/main.go"}, Toolchains, "siderolabs/omni"},
		{[]string{"modules/dagger/dagger/pkg/workspace/files.go"}, Libraries, "dagger/dagger"},
		{[]string{".dagger/modules/transform/reconcile.go"}, Generators, ""},
		{[]string{".github/workflows/check.yaml"}, CI, ""},
		{[]string{"clusters/dev/cluster.yaml"}, Clusters, "dev"},
		{[]string{"docs/decisions/0001-x.md"}, Docs, ""},
		{[]string{"modules/git/git/README.md"}, Docs, gitGit},
		{[]string{"dagger.toml"}, Workspace, ""},
		{nil, Workspace, ""},
		{[]string{
			"modules/a/b/pkg/x/x_test.go", "modules/a/b/pkg/y/y_test.go",
			"modules/a/b/README.md", "modules/c/d/cmd/validate/main.go",
		}, Checks, "c/d"},
		{[]string{"modules/a/b/pkg/x/x_test.go", "README.md"}, Docs, ""},
		{[]string{
			"modules/a/b/cmd/b/go.sum", "modules/a/b/cmd/b/dagger.gen.go",
		}, Toolchains, "a/b"},
		{[]string{
			"modules/a/b/pkg/x.go", "modules/c/d/pkg/x.go", "modules/c/d/pkg/y.go",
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
