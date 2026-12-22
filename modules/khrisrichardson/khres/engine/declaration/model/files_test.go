// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"slices"
	"testing"
)

// A module's own outputs are named in its directory, which InDir gives them,
// and are the only files its module writers write.
func TestInModule(t *testing.T) {
	lock := Files{Outputs: []Output{{
		Kind: Exclusive, InModule: true, Paths: []string{"package.json", "package-lock.json"},
	}}}
	if !lock.WritesInModule("package-lock.json") || lock.WritesInModule("main.go") {
		t.Error("WritesInModule does not follow the declared outputs")
	}

	placed := lock.InDir("modules/npm/cli/cmd/npm")

	want := []string{
		"modules/npm/cli/cmd/npm/package.json", "modules/npm/cli/cmd/npm/package-lock.json",
	}
	if o := placed.Outputs[0]; o.InModule || !slices.Equal(o.Paths, want) {
		t.Errorf("InDir = %+v, want %v", o, want)
	}

	if lock.Outputs[0].Paths[0] != "package.json" {
		t.Error("InDir changed the Files it was given")
	}
}

// A region of a file whose comments start with # is marked by line comments
// when its declaration names the prefix, and a Markdown heading written as a
// marker is no region of Regions, which reads HTML comments alone.
func TestLineCommentRegions(t *testing.T) {
	masked, err := LineCommentRegions("#", "g").Mask(
		"# hand\n/a x\n# BEGIN g\n/b x\n# END g\n/c x\n")
	if err != nil {
		t.Fatal(err)
	}

	if want := "# hand\n/a x\n" + Owned + " g\n/c x\n"; masked.Text != want {
		t.Errorf("Mask text = %q, want %q", masked.Text, want)
	}

	if want := []Value{{"g", "/b x\n"}}; !slices.Equal(masked.Values, want) {
		t.Errorf("Mask values = %q, want %q", masked.Values, want)
	}

	readme := "# BEGIN x\n\nProse.\n\n# END x\n"

	heading, err := Regions().Mask(readme)
	if err != nil || len(heading.Values) != 0 || heading.Text != readme {
		t.Errorf("Regions read a heading as a region: %q, %v", heading.Values, err)
	}

	if _, err := LineCommentRegions("").Mask(readme); err == nil {
		t.Error("LineCommentRegions masked with no comment prefix")
	}
}

// TestBraced checks that Braced returns each pattern Read lists that holds a
// brace, an output's among them, and nothing for a Files with none.
func TestBraced(t *testing.T) {
	f := Files{
		Inputs:  []string{"{.a,.b}.toml", "c/**"},
		Outputs: []Output{{Kind: Exclusive, Paths: []string{"d/{e,f}.json"}}},
	}

	if got, want := f.Braced(), []string{"{.a,.b}.toml", "d/{e,f}.json"}; !slices.Equal(got, want) {
		t.Errorf("Braced = %q, want %q", got, want)
	}

	if got := (Files{Inputs: AllFiles}).Braced(); len(got) != 0 {
		t.Errorf("Braced = %q, want none", got)
	}
}
