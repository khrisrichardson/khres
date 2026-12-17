// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// The files of pinned.
const (
	pinnedYAML   = "a.yaml"
	pinnedReadme = "README.md"
)

// The names of the tests' pins and docs generators.
const (
	pinsGen = "pins"
	docsGen = "docs"
)

// pinned is a YAML file with a source setter and a file setter, and a README
// with two regions.
var pinned = map[string]string{
	pinnedYAML: "image: ghcr.io/a:v1 # kpt-set: ghcr.io/a:${https://github.com/a/a.git}\n" +
		"engine: v2 # kpt-set: ${dagger.toml}\n",
	pinnedReadme: "<!-- BEGIN one -->\n1\n<!-- END one -->\n<!-- BEGIN two -->\n2\n<!-- END two -->\n",
}

func readPinned(file string) (string, error) { return pinned[file], nil }

// Claims conflict when one writes a file whole and another claims any of it,
// or two own the same of it, and not otherwise.
func TestConflicts(t *testing.T) {
	const engineGen, two = "engine", "two"

	sources := workspace.Output{Kind: workspace.Shared, Part: workspace.SourceSetters()}
	engine := workspace.Output{Kind: workspace.Shared, Part: workspace.FileSetters(workspace.Config)}

	whole := workspace.Output{Kind: workspace.Exclusive}
	for _, tc := range []struct {
		name   string
		byFile map[string][]claim
		want   []string
	}{{
		name: "disjoint setters",
		byFile: map[string][]claim{
			pinnedYAML: {{pinsGen, sources}, {engineGen, engine}},
		},
	}, {
		name: "one generator's claims",
		byFile: map[string][]claim{
			pinnedYAML: {{pinsGen, sources}, {pinsGen, whole}},
		},
	}, {
		name: "the same setter",
		byFile: map[string][]claim{
			pinnedYAML: {{pinsGen, sources}, {"other", sources}},
		},
		want: []string{"pins and other both own the setter https://github.com/a/a.git of a.yaml"},
	}, {
		name: "whole and part",
		byFile: map[string][]claim{
			pinnedYAML: {{engineGen, engine}, {"render", whole}},
		},
		want: []string{"render writes a.yaml whole, and engine claims FileSetters(dagger.toml) of it"},
	}, {
		name: "a part the file does not hold",
		byFile: map[string][]claim{
			pinnedReadme: {{engineGen, engine}, {"render", whole}},
		},
	}, {
		name: "whole twice",
		byFile: map[string][]claim{
			pinnedYAML: {{"one", whole}, {two, whole}},
		},
		want: []string{"one and two both write a.yaml whole"},
	}, {
		name: "named regions apart",
		byFile: map[string][]claim{
			pinnedReadme: {
				{"one", workspace.Output{Kind: workspace.Shared, Part: workspace.Regions("one")}},
				{two, workspace.Output{Kind: workspace.Shared, Part: workspace.Regions(two)}},
			},
		},
	}, {
		name: "every region and one",
		byFile: map[string][]claim{
			pinnedReadme: {
				{docsGen, workspace.Output{Kind: workspace.Shared, Part: workspace.Regions()}},
				{two, workspace.Output{Kind: workspace.Shared, Part: workspace.Regions(two)}},
			},
		},
		want: []string{"docs and two both own the region two of README.md"},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			err := conflicts(tc.byFile, readPinned)

			var got []string
			if err != nil {
				got = strings.Split(err.Error(), "\n")
			}

			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("conflicts = %q, want %q", got, tc.want)
			}
		})
	}
}

// A normalizer's claim and a Cleanup yield; every other claim does not.
func TestYields(t *testing.T) {
	normalizer := &workspace.PartKind{Name: "Normalizer", Normalizes: true}

	for _, tc := range []struct {
		o    workspace.Output
		want bool
	}{
		{workspace.Output{Kind: workspace.Shared, Part: workspace.Layout()}, true},
		{workspace.Output{Kind: workspace.Shared, Part: normalizer.Part()}, true},
		{workspace.Output{Kind: workspace.Shared, Part: workspace.Cleanup()}, true},
		{workspace.Output{Kind: workspace.Shared, Part: workspace.Regions()}, false},
		{workspace.Output{Kind: workspace.Exclusive}, false},
	} {
		if got := yields(&tc.o); got != tc.want {
			t.Errorf("%v yields = %v, want %v", tc.o.Part, got, tc.want)
		}
	}
}
