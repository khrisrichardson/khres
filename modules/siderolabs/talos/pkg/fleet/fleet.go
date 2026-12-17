// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package fleet states the layout of a Talos fleet in this workspace: a
// directory with one kustomization per node, under nodes/<role>/<node>, and
// each node's rendered configuration, at rendered/<role>/<node>.yaml. The transformer that
// renders fleets and the checks that validate and verify them all find fleets
// here, so the layout is stated once.
//
// It is a Go package, not a Dagger module, like the workspace package of
// modules/dagger/dagger/pkg. Its types are the core API's, which every
// module's unified client bindings alias.
package fleet

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

const (
	// Nodes is the directory of a fleet that holds one kustomization per
	// node, under nodes/<role>/<node>.
	Nodes = "nodes"
	// Rendered is the directory of a fleet that holds each node's rendered
	// configuration, at rendered/<role>/<node>.yaml.
	Rendered = "rendered"
	// Schematic is the file that holds the Image Factory schematic of the images
	// referenced at or below its directory. It is a schematic, not a Talos
	// document, and no kustomization loads it.
	Schematic = "schematic.yaml"
)

// kustomizations is the pattern of the kustomization of each node of every
// fleet, which make up the fleets.
const kustomizations = "**/" + Nodes + "/*/*/kustomization.yaml"

// Files stands, among the patterns a Files reads, for every file of the
// workspace's Talos fleets: everything below each fleet's root.
const Files = "talos:fleets"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     []string{kustomizations},
		Find:     files,
	})
}

// files returns the patterns of every file of the Talos fleets of source:
// everything below each fleet's root.
func files(ctx context.Context, source tree.Tree) ([]string, error) {
	matches, err := source.Glob(ctx, kustomizations)
	if err != nil {
		return nil, fmt.Errorf("find fleets: %w", err)
	}

	fleets := fromKustomizations(matches)

	out := make([]string, 0, len(fleets))
	for _, f := range fleets {
		out = append(out, path.Join(f.Root, "**"))
	}

	slices.Sort(out)

	return out, nil
}

// Roles are the roles a node may have, the machine types talosctl gen config
// writes a configuration for.
var Roles = []string{"controlplane", "worker"}

// Document reports whether a fleet's YAML file is a Talos document, which is
// every one but a kustomization and a schematic.
func Document(file string) bool {
	base := path.Base(file)

	return base != "kustomization.yaml" && base != Schematic
}

// Fleet is one Talos fleet: its root directory and its nodes.
type Fleet struct {
	Root  string
	Nodes []Node
}

// Node is one node of a fleet.
type Node struct {
	Role string
	Name string
}

// Dir returns the directory of the node's kustomization, relative to its
// fleet's root.
func (n Node) Dir() string {
	return path.Join(Nodes, n.Role, n.Name)
}

// RenderedFile returns the node's rendered configuration, relative to its
// fleet's rendered directory.
func (n Node) RenderedFile() string {
	return path.Join(n.Role, n.Name+".yaml")
}

// RenderedDir returns the fleet's rendered directory.
func (f Fleet) RenderedDir() string {
	return path.Join(f.Root, Rendered)
}

// RenderedFiles returns the paths in src of the fleet's rendered
// configurations for role: the files there are, whichever nodes the fleet has.
func (f Fleet) RenderedFiles(
	ctx context.Context, src *core.Directory, role string,
) ([]string, error) {
	files, err := src.Directory(f.Root).Glob(ctx, Rendered+"/"+role+"/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("%s: find rendered nodes: %w", f.Root, err)
	}

	for i, file := range files {
		files[i] = path.Join(f.Root, file)
	}

	return files, nil
}

// Find returns the fleets in src, sorted by root, each with its nodes sorted by
// role and name. A fleet is a directory with a
// nodes/<role>/<node>/kustomization.yaml; the role is not checked against
// Roles, which is for the renderer to enforce.
func Find(ctx context.Context, src *core.Directory) ([]Fleet, error) {
	matches, err := src.Glob(ctx, kustomizations)
	if err != nil {
		return nil, fmt.Errorf("find fleets: %w", err)
	}

	return fromKustomizations(matches), nil
}

// AllRenderedFiles returns every rendered node configuration in src: each
// rendered/<role>/<node>.yaml, whether or not a fleet's nodes still produce it.
func AllRenderedFiles(ctx context.Context, src *core.Directory) ([]string, error) {
	files, err := src.Glob(ctx, "**/"+Rendered+"/*/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("find rendered nodes: %w", err)
	}

	return files, nil
}

// fromKustomizations returns the fleets that the node kustomizations at paths,
// each <root>/nodes/<role>/<node>/kustomization.yaml, make up.
func fromKustomizations(paths []string) []Fleet {
	byRoot := map[string]*Fleet{}

	for _, p := range paths {
		nodeDir := path.Dir(p)
		roleDir := path.Dir(nodeDir)
		root := path.Dir(path.Dir(roleDir))

		f, ok := byRoot[root]
		if !ok {
			f = &Fleet{Root: root}
			byRoot[root] = f
		}

		f.Nodes = append(f.Nodes, Node{Role: path.Base(roleDir), Name: path.Base(nodeDir)})
	}

	fleets := make([]Fleet, 0, len(byRoot))
	for _, f := range byRoot {
		slices.SortFunc(f.Nodes, func(a, b Node) int {
			return strings.Compare(a.Role+"/"+a.Name, b.Role+"/"+b.Name)
		})
		fleets = append(fleets, *f)
	}

	slices.SortFunc(fleets, func(a, b Fleet) int { return strings.Compare(a.Root, b.Root) })

	return fleets
}
