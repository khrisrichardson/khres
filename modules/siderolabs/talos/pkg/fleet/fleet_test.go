// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

const (
	roleWorker       = "worker"
	roleControlplane = "controlplane"

	// controlplane and worker are legacy v1alpha1 patches that set a role.
	controlplane = "version: v1alpha1\nmachine:\n  type: controlplane\n"
	worker       = "version: v1alpha1\nmachine:\n  type: worker\n"
	// timeSync is a typed Talos document that sets no role.
	timeSync = "apiVersion: v1alpha1\nkind: TimeSyncConfig\nenabled: true\n"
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
		}, Unbuilt: []string{"fleets/b/nodes/worker/w1/notes"}},
		{Root: "site", Nodes: []Node{
			{roleControlplane, "alpha", "site/machines/all/alpha"},
			{roleControlplane, "beta", "site/machines/all/beta"},
		}},
	}
	if got := fleets(t, files); !reflect.DeepEqual(got, want) {
		t.Errorf("fleetsOf = %+v, want %+v", got, want)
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
			Unbuilt: []string{"a/extra"},
		},
		{
			Root: "a/b", Nodes: []Node{{roleWorker, "x2", "a/b/nodes/worker/x2"}},
			Unbuilt: []string{"a/b/stray"},
		},
	}
	if got := fleets(t, files); !reflect.DeepEqual(got, want) {
		t.Errorf("fleetsOf = %+v, want %+v", got, want)
	}
}

// Each fleet is contributed to kustomization.BuiltElsewhere, so kustomize's
// roots hold none at or under a fleet's root, a node or one built by nothing,
// and every root beside it.
func TestBuiltElsewhere(t *testing.T) {
	if err := discovery.Unregistered([]string{kustomization.BuiltElsewhere}); err != nil {
		t.Fatal(err)
	}

	files := tree.Files{
		"fleets/a/kustomization.yaml":                 kustomizationOf("web.yaml"),
		"fleets/a/web.yaml":                           deployment,
		"fleets/a/nodes/worker/w1/kustomization.yaml": kustomizationOf("role.yaml"),
		"fleets/a/nodes/worker/w1/role.yaml":          worker,
		"fleets/a/extra/kustomization.yaml":           kustomizationOf("web.yaml"),
		"fleets/a/extra/web.yaml":                     deployment,
		"fleets/a-two/kustomization.yaml":             kustomizationOf("web.yaml"),
		"fleets/a-two/web.yaml":                       deployment,
		"apps/web/kustomization.yaml":                 kustomizationOf("web.yaml"),
		"apps/web/web.yaml":                           deployment,
	}

	roots, err := discovery.Collection(kustomization.Roots)
	if err != nil {
		t.Fatal(err)
	}

	found, err := roots.Items(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	got := slices.Sorted(maps.Keys(found))
	if want := []string{"apps/web", "fleets/a-two"}; !slices.Equal(got, want) {
		t.Errorf("Roots = %q, want %q", got, want)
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
		{Root: ".", Nodes: []Node{{roleWorker, "patches", "x/shared/patches"}}},
		{Root: "x", Nodes: []Node{{roleWorker, "c", "x/a/b/c"}}},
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

// A rendered configuration is known by the renderer's header and its Talos
// documents.
func TestIsRendered(t *testing.T) {
	header := RenderedHeader("f/nodes/worker/w1")

	for contents, want := range map[string]bool{
		header + worker:                   true,
		header + deployment:               false,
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
