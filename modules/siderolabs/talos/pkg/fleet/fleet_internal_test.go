// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	roleWorker       = "worker"
	roleControlplane = "controlplane"

	// controlplane and worker are legacy v1alpha1 patches that set a role.
	controlplane = "version: v1alpha1\nmachine:\n  type: controlplane\n"
	worker       = "version: v1alpha1\nmachine:\n  type: worker\n"
	// timeSync is a typed Talos document that sets no role.
	timeSync = "apiVersion: v1alpha1\nkind: TimeSyncConfig\nenabled: true\n"
	// roleA is the role document of the node of fleet a, and belowA the pattern
	// of everything below that fleet's root.
	roleA  = "a/nodes/worker/w1/role.yaml"
	belowA = "a/**"
	// deployment is a Kubernetes manifest, no Talos document.
	deployment = "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n"
)

// kustomizationOf returns a kustomization of resources.
func kustomizationOf(resources ...string) string {
	return "resources:\n- " + strings.Join(resources, "\n- ") + "\n"
}

// fleets returns the fleets of files, failing the test on an error.
func fleets(t *testing.T, files tree.Files) []Fleet {
	t.Helper()

	got, err := fleetsOf(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// A fleet is found in today's layout, nodes/<role>/<node> below its root, and
// in another, its role from machine.type and its root three above each node.
func TestFind(t *testing.T) {
	node := kustomizationOf("../../../base", "role.yaml")
	files := tree.Files{
		// Today's layout: a shared base, and one directory per node.
		"fleets/b/base/kustomization.yaml":                   kustomizationOf("time.yaml"),
		"fleets/b/base/time.yaml":                            timeSync,
		"fleets/b/nodes/controlplane/cp1/kustomization.yaml": node,
		"fleets/b/nodes/controlplane/cp1/role.yaml":          controlplane,
		"fleets/b/nodes/worker/w1/kustomization.yaml":        node,
		"fleets/b/nodes/worker/w1/role.yaml":                 worker,
		"fleets/b/schematic.yaml":                            "customization: {}\n",
		"fleets/b/nodes/worker/w1/notes/kustomization.yaml":  kustomizationOf("web.yaml"),
		"fleets/b/nodes/worker/w1/notes/web.yaml":            deployment,
		// Another layout: roles in bases, nodes side by side, no nodes/ directory.
		"site/machines/roles/control/kustomization.yaml": kustomizationOf("role.yaml"),
		"site/machines/roles/control/role.yaml":          controlplane,
		"site/machines/all/alpha/kustomization.yaml":     kustomizationOf("../../roles/control"),
		"site/machines/all/beta/kustomization.yaml":      kustomizationOf("../../roles/control"),
		"apps/web/kustomization.yaml":                    kustomizationOf("deployment.yaml"),
		"apps/web/deployment.yaml":                       deployment,
	}

	want := []Fleet{
		{Root: "fleets/b", Nodes: []Node{
			{roleControlplane, "cp1", "fleets/b/nodes/controlplane/cp1"},
			{roleWorker, "w1", "fleets/b/nodes/worker/w1"},
		}, Documents: []string{
			"fleets/b/base/time.yaml",
			"fleets/b/nodes/controlplane/cp1/role.yaml",
			"fleets/b/nodes/worker/w1/role.yaml",
		}, Unbuilt: []string{"fleets/b/nodes/worker/w1/notes"}},
		{Root: "site", Nodes: []Node{
			{roleControlplane, "alpha", "site/machines/all/alpha"},
			{roleControlplane, "beta", "site/machines/all/beta"},
		}, Documents: []string{"site/machines/roles/control/role.yaml"}},
	}
	if got := fleets(t, files); !reflect.DeepEqual(got, want) {
		t.Errorf("fleetsOf = %+v, want %+v", got, want)
	}
}

// Each fleet is an item, keyed by its root, that reads everything below it, and
// the stand-in for all of them finds what every item reads.
func TestItems(t *testing.T) {
	source := tree.Files{
		"a/nodes/worker/w1/kustomization.yaml": kustomizationOf("role.yaml"),
		roleA:                                  worker,
		"nodes/worker/w2/kustomization.yaml":   kustomizationOf("role.yaml"),
		"nodes/worker/w2/role.yaml":            worker,
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{"a": {belowA}, ".": {"**"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}

	all, err := files(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"**", belowA}; !slices.Equal(all, want) {
		t.Errorf("files = %q, want %q", all, want)
	}
}

// A fleet's documents are what its nodes reach as resources: a patch that two
// fleets share, outside both, and one that Talos cannot read, but no file that
// no node reaches. The fleet's item reads the shared one too.
func TestDocuments(t *testing.T) {
	const shared = "patches/time.yaml"

	const patches = "../../../../patches"

	source := tree.Files{
		"patches/kustomization.yaml":           kustomizationOf("time.yaml"),
		shared:                                 timeSync,
		"a/nodes/worker/w1/kustomization.yaml": kustomizationOf(patches, "role.yaml", "bad.yaml"),
		roleA:                                  worker,
		"a/nodes/worker/w1/bad.yaml":           "kind: Unknown\n",
		"a/nodes/worker/w1/stray.yaml":         deployment,
		"b/nodes/worker/w2/kustomization.yaml": kustomizationOf(patches, "role.yaml"),
		"b/nodes/worker/w2/role.yaml":          worker,
	}

	want := map[string][]string{
		"a": {"a/nodes/worker/w1/bad.yaml", roleA, shared},
		"b": {"b/nodes/worker/w2/role.yaml", shared},
	}

	for _, f := range fleets(t, source) {
		if !slices.Equal(f.Documents, want[f.Root]) {
			t.Errorf("%s: Documents = %q, want %q", f.Root, f.Documents, want[f.Root])
		}
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	patterns := map[string][]string{"a": {belowA, shared}, "b": {"b/**", shared}}
	if !reflect.DeepEqual(got, patterns) {
		t.Errorf("items = %q, want %q", got, patterns)
	}
}

// A kustomization below a fleet's root that no other includes and that is no
// node is unbuilt, in the nearest fleet when fleets nest; one below no fleet
// is not.
func TestFindUnbuilt(t *testing.T) {
	node := kustomizationOf("role.yaml")
	files := tree.Files{
		"a/nodes/worker/x1/kustomization.yaml":   node,
		"a/nodes/worker/x1/role.yaml":            worker,
		"a/extra/kustomization.yaml":             kustomizationOf("web.yaml"),
		"a/extra/web.yaml":                       deployment,
		"a/b/nodes/worker/x2/kustomization.yaml": node,
		"a/b/nodes/worker/x2/role.yaml":          worker,
		"a/b/stray/kustomization.yaml":           kustomizationOf("web.yaml"),
		"a/b/stray/web.yaml":                     deployment,
		"a/included/kustomization.yaml":          kustomizationOf("web.yaml"),
		"a/included/web.yaml":                    deployment,
		"apps/kustomization.yaml":                kustomizationOf("../a/included"),
		"web/kustomization.yaml":                 kustomizationOf("web.yaml"),
		"web/web.yaml":                           deployment,
	}

	want := []Fleet{
		{
			Root: "a", Nodes: []Node{{roleWorker, "x1", "a/nodes/worker/x1"}},
			Documents: []string{"a/nodes/worker/x1/role.yaml"},
			Unbuilt:   []string{"a/extra"},
		},
		{
			Root: "a/b", Nodes: []Node{{roleWorker, "x2", "a/b/nodes/worker/x2"}},
			Documents: []string{"a/b/nodes/worker/x2/role.yaml"},
			Unbuilt:   []string{"a/b/stray"},
		},
	}
	if got := fleets(t, files); !reflect.DeepEqual(got, want) {
		t.Errorf("fleetsOf = %+v, want %+v", got, want)
	}
}

// Each fleet's root is a fleet's to build, but one at the workspace's root,
// which would name every kustomization, is named by its nodes, and kustomize
// builds what else is there, so nothing there is unbuilt.
func TestBuiltElsewhere(t *testing.T) {
	const (
		web  = "apps/web"
		node = "nodes/worker/w1"
	)

	for _, c := range []struct {
		name    string
		roots   []string
		want    []string
		unbuilt []string
	}{
		{"below the root", []string{"two", "one"}, []string{"one", "two"}, nil},
		{"at the root", []string{"."}, []string{node}, nil},
		{
			"at the root and below it",
			[]string{".", "apps"},
			[]string{"apps", node},
			[]string{web},
		},
		{"none", nil, nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := tree.Files{
				web + "/kustomization.yaml": kustomizationOf("web.yaml"),
				web + "/web.yaml":           deployment,
			}

			for _, root := range c.roots {
				dir := path.Join(root, node)
				files[dir+"/kustomization.yaml"] = kustomizationOf("role.yaml")
				files[dir+"/role.yaml"] = worker
			}

			found := fleets(t, files)
			if got := BuiltElsewhere(found); !slices.Equal(got, c.want) {
				t.Errorf("BuiltElsewhere = %q, want %q", got, c.want)
			}

			var unbuilt []string
			for _, f := range found {
				unbuilt = append(unbuilt, f.Unbuilt...)
			}

			if !slices.Equal(unbuilt, c.unbuilt) {
				t.Errorf("Unbuilt = %q, want %q", unbuilt, c.unbuilt)
			}
		})
	}
}

// A kustomization that builds no Talos documents is no node, wherever it is.
func TestFindNoTalos(t *testing.T) {
	files := tree.Files{
		"x/nodes/worker/w1/kustomization.yaml": kustomizationOf("web.yaml"),
		"x/nodes/worker/w1/web.yaml":           deployment,
	}
	if got := fleets(t, files); len(got) != 0 {
		t.Errorf("fleetsOf = %+v, want no fleet", got)
	}
}

// A node whose documents set no machine.type fails, naming it.
func TestFindNoRole(t *testing.T) {
	files := tree.Files{
		"x/nodes/worker/w1/kustomization.yaml": kustomizationOf("time.yaml"),
		"x/nodes/worker/w1/time.yaml":          timeSync,
	}

	_, err := fleetsOf(t.Context(), files)
	if err == nil || !strings.Contains(err.Error(), "x/nodes/worker/w1") ||
		!strings.Contains(err.Error(), "machine.type") {
		t.Errorf("fleetsOf = %v, want an error naming the node and machine.type", err)
	}
}

// A base whose last includer is gone, but which sets machine.type, is taken
// for a node: the static reading cannot tell it from one.
func TestFindOrphanedBase(t *testing.T) {
	files := tree.Files{
		"x/shared/patches/kustomization.yaml": kustomizationOf("role.yaml"),
		"x/shared/patches/role.yaml":          worker,
		"x/a/b/c/kustomization.yaml":          kustomizationOf("time.yaml", "role.yaml"),
		"x/a/b/c/time.yaml":                   timeSync,
		"x/a/b/c/role.yaml":                   worker,
	}

	want := []Fleet{
		{
			Root: ".", Nodes: []Node{{roleWorker, "patches", "x/shared/patches"}},
			Documents: []string{"x/shared/patches/role.yaml"},
		},
		{
			Root: "x", Nodes: []Node{{roleWorker, "c", "x/a/b/c"}},
			Documents: []string{"x/a/b/c/role.yaml", "x/a/b/c/time.yaml"},
		},
	}
	if got := fleets(t, files); !reflect.DeepEqual(got, want) {
		t.Errorf("fleetsOf = %+v, want %+v", got, want)
	}
}

// Two nodes of a fleet of one name would render to one file, so find fails,
// naming both.
func TestFindDuplicateName(t *testing.T) {
	files := tree.Files{
		"f/nodes/a/cp-1/kustomization.yaml": kustomizationOf("role.yaml"),
		"f/nodes/a/cp-1/role.yaml":          controlplane,
		"f/nodes/b/cp-1/kustomization.yaml": kustomizationOf("role.yaml"),
		"f/nodes/b/cp-1/role.yaml":          controlplane,
	}

	_, err := fleetsOf(t.Context(), files)
	if err == nil || !strings.Contains(err.Error(), "f/nodes/a/cp-1") ||
		!strings.Contains(err.Error(), "f/nodes/b/cp-1") {
		t.Errorf("fleetsOf = %v, want an error naming both nodes", err)
	}
}

// A schematic is known by Image Factory's schema, whatever its name; a file
// named schematic.yaml that holds something else is no schematic.
func TestIsSchematic(t *testing.T) {
	for contents, want := range map[string]bool{
		"customization:\n  systemExtensions:\n    officialExtensions: [siderolabs/iscsi-tools]\n": true,
		"customization: {}\noverlay:\n  name: rpi_generic\n":                                      true,
		"customization: {}\nmachine: {}\n":                                                        false,
		"installer: factory.talos.dev/installer\n":                                                false,
		"not: [yaml": false,
	} {
		if got := IsSchematic(contents); got != want {
			t.Errorf("IsSchematic(%q) = %v, want %v", contents, got, want)
		}
	}

	for file, want := range map[string]bool{
		"base/installer.yaml":     true,
		"base/kustomization.yaml": false,
		"images/factory.yaml":     false,
		"schematic.yaml":          true,
	} {
		contents := timeSync
		if file == "images/factory.yaml" {
			contents = "customization: {}\n"
		}

		if got := Document(file, contents); got != want {
			t.Errorf("Document(%q) = %v, want %v", file, got, want)
		}
	}
}

// A document that sets a role alone sets nothing besides; one that sets more
// names each field, and one that sets no role, or is not alone in its file, is
// no role document.
func TestBesidesRole(t *testing.T) {
	for name, c := range map[string]struct {
		contents string
		besides  []string
		ok       bool
	}{
		"role alone": {contents: worker, ok: true},
		"role and more": {
			contents: worker + "  time:\n    disabled: false\ncluster:\n  clusterName: a\n",
			besides:  []string{"cluster", "machine.time"}, ok: true,
		},
		"typed":         {contents: timeSync},
		"no role":       {contents: "version: v1alpha1\nmachine:\n  time:\n    disabled: false\n"},
		"two documents": {contents: worker + "---\n" + timeSync},
		"no mapping":    {contents: "- a\n"},
	} {
		besides, ok := BesidesRole(c.contents)
		if ok != c.ok || !slices.Equal(besides, c.besides) {
			t.Errorf("%s: BesidesRole = %q, %v; want %q, %v", name, besides, ok, c.besides, c.ok)
		}
	}
}

// A rendered configuration is known by the renderer's header, whole and first,
// whether or not Talos's types read what follows it.
func TestIsRendered(t *testing.T) {
	header := RenderedHeader("f/nodes/worker/w1")

	for contents, want := range map[string]bool{
		header + worker:                   true,
		header + deployment:               true,
		header:                            true,
		Header + "elsewhere.\n" + worker:  false,
		"\n" + header + worker:            false,
		"# Some other header.\n" + worker: false,
		worker:                            false,
	} {
		if got := IsRendered(contents); got != want {
			t.Errorf("IsRendered(%q) = %v, want %v", contents, got, want)
		}
	}
}

func TestLayout(t *testing.T) {
	f := Fleet{Root: "fleets/b"}

	n := Node{Role: roleWorker, Name: "w1"}
	if got := f.RenderedDir() + "/" + n.RenderedFile(); got != "fleets/b/rendered/worker/w1.yaml" {
		t.Errorf("rendered file = %q", got)
	}
}

// A fleet in a directory whose path means another as a pattern reads what is
// below it, and nothing of the other.
func TestItemsNamedAsPatterns(t *testing.T) {
	const root = "[ab]"

	source := tree.Files{
		root + "/nodes/worker/w1/kustomization.yaml": kustomizationOf("role.yaml"),
		root + "/nodes/worker/w1/role.yaml":          worker,
		roleA:                                        worker,
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	read, err := source.Matching(t.Context(), got[root])
	if want := []string{
		root + "/nodes/worker/w1/kustomization.yaml", root + "/nodes/worker/w1/role.yaml",
	}; err != nil || !slices.Equal(read, want) {
		t.Errorf("%s reads %q, %v; want %q", root, read, err, want)
	}
}
