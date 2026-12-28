// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	// validatePath is kustomize-validate's path below any repository's
	// modules.
	validatePath = "kubernetes-sigs/kustomize/cmd/validate"
	// ordinary, fleetNode and beside are root kustomizations: one of
	// Kubernetes resources, one in fleet, and one in a directory whose name
	// begins with fleet's.
	ordinary  = "apps/web"
	fleetDir  = "fleets/a"
	fleetNode = fleetDir + "/nodes/worker/w1"
	beside    = "fleets/a-two"
)

// threeRoots is a workspace of ordinary, fleetNode and beside.
func threeRoots() tree.Files {
	files := tree.Files{}
	for _, dir := range []string{ordinary, fleetNode, beside} {
		files[dir+"/kustomization.yaml"] = "resources:\n- a.yaml\n"
	}

	return files
}

// kustomize-validate is told by the end of its source, whatever the workspace
// names it, wherever the source is and however it is pinned; another module of
// the same words is not one.
func TestValidateModules(t *testing.T) {
	for source, want := range map[string]bool{
		"modules/" + validatePath:                                             true,
		"./modules/" + validatePath + "/":                                     true,
		"github.com/o/r/modules/" + validatePath + "@0123abc":                 true,
		"github.com/o/r/modules/" + validatePath + "@release/v1":              true,
		"https://github.com/o/r.git#main:modules/" + validatePath:             true,
		"git@github.com:o/r/modules/" + validatePath + "@0123abc":             true,
		"github.com/o/r/modules/" + validatePath + "/other":                   false,
		"github.com/o/r/modules/kubernetes-sigs/kustomize/cmd/kustomize@0123": false,
		"modules/other-kubernetes-sigs/kustomize/cmd/validate":                false,
	} {
		got, err := ValidateModules("[modules.renamed]\nsource = \"" + source + "\"\n")
		if err != nil || (len(got) == 1 && got[0] == "renamed") != want {
			t.Errorf("ValidateModules(%s) = %q, %v, want it found %v", source, got, err, want)
		}
	}

	got, err := ValidateModules("[modules.b]\nsource = \"modules/" + validatePath + "\"\n" +
		"[modules.a]\nsource = \"github.com/o/r/modules/" + validatePath + "@0123\"\n")
	if want := []string{"a", "b"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ValidateModules = %q, %v, want %q", got, err, want)
	}
}

// Roots leaves out what lies at or under a directory the setting names, of
// each kustomize-validate dagger.toml records, and keeps every root beside it;
// the same setting of another module leaves out nothing.
func TestRootsBuiltElsewhere(t *testing.T) {
	const (
		check  = "[modules.renamed]\nsource = \"github.com/o/r/modules/" + validatePath + "@0123\"\n"
		second = "[modules.second]\nsource = \"modules/" + validatePath + "\"\n"
		other  = "[modules.other]\nsource = \"modules/o/r/cmd/other\"\n"
	)

	all := []string{ordinary, fleetNode, beside}

	for _, c := range []struct {
		name, config string
		want         []string
	}{
		{"no dagger.toml", "", all},
		{"no setting", check, all},
		{"a fleet", check + setting("renamed", fleetDir), []string{ordinary, beside}},
		{"a trailing slash", check + setting("renamed", "./"+fleetDir+"/"), []string{ordinary, beside}},
		{"the root", check + setting("renamed", "."), nil},
		{
			"two modules",
			check + setting("renamed", fleetDir) + second + setting("second", ordinary),
			[]string{beside},
		},
		{"another module's", check + other + setting("other", fleetDir), all},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := threeRoots()
			if c.config != "" {
				files["dagger.toml"] = c.config
			}

			d, err := discovery.Collection(Roots)
			if err != nil {
				t.Fatal(err)
			}

			found, err := d.Items(t.Context(), files)
			if err != nil {
				t.Fatal(err)
			}

			want := slices.Sorted(slices.Values(c.want))
			if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, want) {
				t.Errorf("Roots = %q, want %q", got, want)
			}
		})
	}
}

// setting is the table that sets module's builtElsewhere to directory.
func setting(module, directory string) string {
	return "[modules." + module + ".settings]\nbuiltElsewhere = [\"" + directory + "\"]\n"
}

// LeaveOut names the roots each directory leaves out, and Kept keeps the rest:
// what Roots keeps when dagger.toml names the same directories. A directory
// that leaves out none is refused.
func TestLeaveOut(t *testing.T) {
	left, err := LeaveOut(t.Context(), threeRoots(), []string{fleetDir})
	if err != nil {
		t.Fatal(err)
	}

	want := []LeftOut{{Directory: fleetDir, Roots: []string{fleetNode}}}
	if !reflect.DeepEqual(left, want) {
		t.Errorf("LeaveOut = %+v, want %+v", left, want)
	}

	kept := Kept([]string{ordinary, fleetNode, beside}, left)
	if want := []string{ordinary, beside}; !slices.Equal(kept, want) {
		t.Errorf("Kept = %q, want %q", kept, want)
	}

	const line = `built elsewhere: left out ["fleets/a/nodes/worker/w1"], under "fleets/a"`
	if got := left[0].String(); got != line {
		t.Errorf("String = %s, want %s", got, line)
	}

	_, err = LeaveOut(t.Context(), threeRoots(), []string{fleetDir, "gone"})
	if err == nil || !strings.Contains(err.Error(), `"gone"`) {
		t.Errorf("LeaveOut with a directory of no root = %v, want it refused by name", err)
	}

	everything, err := LeaveOut(t.Context(), threeRoots(), []string{"."})
	if err != nil || len(everything) != 1 || len(everything[0].Roots) != 3 {
		t.Errorf("LeaveOut(.) = %+v, %v, want every root", everything, err)
	}
}

// The setting names directories, not globs: a glob character in one stands for
// itself, so a directory of such a name leaves out what is under it alone, and
// a glob leaves out nothing.
func TestUnder(t *testing.T) {
	for _, c := range []struct {
		root, directory string
		want            bool
	}{
		{fleetNode, fleetDir, true},
		{fleetDir, fleetDir, true},
		{"fleets/ab", fleetDir, false},
		{fleetNode, ".", true},
		{fleetNode, "fleets/*", false},
		{"fleets/*/n", "fleets/*", true},
		{fleetNode, "fleets/?", false},
		{"fleets/?/n", "fleets/?", true},
		{fleetNode, "fleets/[a]", false},
		{"fleets/[a]/n", "fleets/[a]", true},
		{"!a/n", "!a", true},
		{`a\b/n`, `a\b`, true},
	} {
		got, err := tree.AtOrUnder(c.root, under(c.directory))
		if err != nil || got != c.want {
			t.Errorf("%s under %s = %v, %v, want %v", c.root, c.directory, got, err, c.want)
		}
	}
}
