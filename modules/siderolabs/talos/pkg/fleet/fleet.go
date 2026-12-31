// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package fleet finds the workspace's Talos fleets by their documents, not by
// where they are kept. A node is a kustomization that no other includes and
// whose resources and components reach Talos machine configuration, as
// Talos's own machinery/config reads it; its role is the machine.type that
// configuration sets, and its name is its directory's. An Image Factory
// schematic is a YAML file of Image Factory's schema, whatever its name, and
// a node's rendered configuration is a file that carries the renderer's
// header. The transformer that renders fleets and
// the checks that validate and verify them all find fleets here, so the rules
// are stated once. BuiltElsewhere names the directories of the kustomizations
// that are the fleets' to build, which kustomize alone cannot.
//
// It is a Go package, not a Dagger module, like the declaration package of
// modules/khrisrichardson/khres/engine. Its types are the core API's, which every
// module's unified client bindings alias.
package fleet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

const (
	// Rendered is the directory a fleet's rendered configurations are written
	// in, at rendered/<role>/<node>.yaml.
	Rendered = "rendered"
	// Schematic is the setter, ${schematic.yaml}, that a reference to an Image
	// Factory image derives its schematic ID from: the nearest schematic at or
	// above the file that holds it, as IsSchematic tells one, whatever the
	// schematic's file is named.
	Schematic = "schematic.yaml"
	// Header begins the first line of every rendered configuration, followed by
	// the node's kustomization directory and the renderer's name.
	Header = "# Rendered from "
	// renderer ends the header's line, naming what wrote the file.
	renderer = " by talos-transform/render; do not edit."
)

// renderedFromNode is where a node's rendered configuration is written,
// relative to its kustomization's directory: rendered/<role>/<node>.yaml in
// the directory three above, its fleet's. It is fixed until a generator's
// outputs can follow a consumer's setting, #504, when the location becomes
// the consumer's to declare.
const renderedFromNode = "../../../" + Rendered

// workspaceRoot is the root of a fleet whose nodes render into rendered at the
// workspace's own root.
const workspaceRoot = "."

// Files stands, among the patterns a Files reads, for every file of the
// workspace's Talos fleets: everything below each fleet's root, and the
// documents its nodes reach elsewhere.
const Files = "talos:fleets"

// Roots are the workspace's Talos fleets, as a collection: each keyed by its
// root and reading everything below it, and the documents its nodes reach
// elsewhere.
const Roots = "talos:fleet-roots"

// yamlFiles are the files a Talos document, a schematic or a rendered
// configuration may be.
var yamlFiles = []string{"**/*.yaml", "**/*.yml"}

//nolint:gochecknoinits // an owner registers its stand-in, and a contributor contributes, in init
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     yamlFiles,
		Find:     files,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: Roots,
		From:     yamlFiles,
		// A kustomization anywhere may build on one below a fleet's root.
		Within: []string{Files, kustomization.References},
		Items:  items,
	})
}

// files returns the patterns of every file of the Talos fleets of source, as
// items gives each fleet's.
func files(ctx context.Context, source tree.Tree) ([]string, error) {
	fleets, err := items(ctx, source)
	if err != nil {
		return nil, err
	}

	out := slices.Concat(slices.Collect(maps.Values(fleets))...)
	slices.Sort(out)

	return slices.Compact(out), nil
}

// items returns the Talos fleets of source, each by its root, with the pattern
// of everything below it, and each document its nodes reach elsewhere, such as
// a patch that several fleets share.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	fleets, err := fleetsOf(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(fleets))
	for _, f := range fleets {
		patterns := []string{path.Join(tree.Exactly(f.Root), "**")}

		for _, file := range f.Documents {
			if f.Root != workspaceRoot && !strings.HasPrefix(file, f.Root+"/") {
				patterns = append(patterns, tree.Exactly(file))
			}
		}

		out[f.Root] = patterns
	}

	return out, nil
}

// Roles are the roles a node may have, the machine types talosctl gen config
// writes a configuration for.
var Roles = []string{"controlplane", "worker"}

// Document reports whether a fleet's YAML file, of name file and with
// contents, is a Talos document: every one but a kustomization, which
// kustomize reads by its name, and a schematic, which IsSchematic tells by its
// schema.
func Document(file, contents string) bool {
	return !slices.Contains(kustomization.Files, path.Base(file)) && !IsSchematic(contents)
}

// IsSchematic reports whether contents is an Image Factory schematic: a YAML
// mapping of a customization, and an overlay if it has one, Image Factory's
// schema.
func IsSchematic(contents string) bool {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil {
		return false
	}

	if _, ok := doc["customization"]; !ok {
		return false
	}

	for key := range doc {
		if key != "customization" && key != "overlay" {
			return false
		}
	}

	return true
}

// BesidesRole returns what contents sets besides a node's role, by its path in
// the document, sorted, and whether contents is one v1alpha1 document that sets
// a role, machine.type. Talos has no typed document for the role, so a fleet
// sets it in one of these, which should set nothing else.
func BesidesRole(contents string) (besides []string, ok bool) {
	var doc map[string]any

	dec := yaml.NewDecoder(strings.NewReader(contents))
	if err := dec.Decode(&doc); err != nil {
		return nil, false
	}

	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, false
	}

	if _, types := documents(contents); len(types) != 1 {
		return nil, false
	}

	for key := range doc {
		if key != "version" && key != "machine" {
			besides = append(besides, key)
		}
	}

	machine, _ := doc["machine"].(map[string]any)
	for key := range machine {
		if key != "type" {
			besides = append(besides, "machine."+key)
		}
	}

	slices.Sort(besides)

	return besides, true
}

// Fleet is one Talos fleet: the directory its nodes render into, rendered
// below Root, and its nodes.
//
// Documents are the YAML files its nodes' kustomizations reach as resources,
// below Root or elsewhere. Its nodes are made of them, so each is to be a Talos
// document, whether or not Talos can read it as one.
//
// Unbuilt are the directories of the kustomizations below Root that no other
// includes and that are no node: kustomize alone does not build a fleet, and
// no node builds on them, so nothing builds them. A fleet at the workspace's
// root has none, since kustomize builds all there but its nodes, as
// BuiltElsewhere says.
type Fleet struct {
	Root      string
	Nodes     []Node
	Documents []string
	Unbuilt   []string
}

// Node is one node of a fleet: its role, its name, and its kustomization's
// directory in the workspace.
type Node struct {
	Role string
	Name string
	Path string
}

// RenderedFile returns the node's rendered configuration, relative to its
// fleet's rendered directory.
func (n Node) RenderedFile() string {
	return path.Join(n.Role, n.Name+".yaml")
}

// BuiltElsewhere returns the directories whose kustomizations are fleets' to
// build, not kustomize's alone, sorted: each fleet's root, whose documents are
// Talos's, not Kubernetes resources. A fleet at the workspace's root would
// name the whole workspace, every ordinary kustomization in it, so its nodes'
// directories stand for it.
func BuiltElsewhere(fleets []Fleet) []string {
	var out []string

	for _, f := range fleets {
		if f.Root != workspaceRoot {
			out = append(out, f.Root)

			continue
		}

		for _, n := range f.Nodes {
			out = append(out, n.Path)
		}
	}

	slices.Sort(out)

	return out
}

// RenderedDir returns the fleet's rendered directory.
func (f *Fleet) RenderedDir() string {
	return path.Join(f.Root, Rendered)
}

// RenderedFiles returns the paths in src of the fleet's rendered
// configurations for role: the files there are, whichever nodes the fleet
// has.
func (f *Fleet) RenderedFiles(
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

// Find returns the fleets in src, sorted by root, each with its nodes sorted
// by role and name: the nodes, as the package doc tells them, grouped by the
// directory they render into. It fails on a node whose configuration sets no
// machine.type, or two, on two nodes of a fleet of one name, which would
// render to one file, and on a node that would render above the workspace.
// The role is not checked against Roles, which is for the renderer to enforce.
func Find(ctx context.Context, src *core.Directory) ([]Fleet, error) {
	return fleetsOf(ctx, treedirectory.Tree{Directory: src})
}

// IsRendered reports whether contents is a node's rendered configuration: its
// first line is the renderer's header. The rest may still be none that Talos's
// types read, as when a later Talos rendered it, which is for a reader such as
// Images to fail on, not a reason to pass the node over.
func IsRendered(contents string) bool {
	first, _, _ := strings.Cut(contents, "\n")

	return strings.HasPrefix(first, Header) && strings.HasSuffix(first, renderer)
}

// RenderedHeader returns the first line of the rendered configuration of the
// node whose kustomization is in dir.
func RenderedHeader(dir string) string {
	return Header + dir + renderer + "\n"
}

// AllRenderedFiles returns every rendered node configuration in src, as
// IsRendered tells one, whether or not a fleet's nodes still produce it.
func AllRenderedFiles(ctx context.Context, src *core.Directory) ([]string, error) {
	source := treedirectory.Tree{Directory: src}

	matches, err := source.Search(ctx, "^"+regexp.QuoteMeta(Header), yamlFiles)
	if err != nil {
		return nil, fmt.Errorf("find rendered nodes: %w", err)
	}

	var out []string

	for _, m := range matches {
		contents, err := source.Contents(ctx, m.File)
		if err != nil {
			return nil, err
		}

		if IsRendered(contents) {
			out = append(out, m.File)
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// fleetsOf returns the fleets of source, as Find does.
func fleetsOf(ctx context.Context, source tree.Tree) ([]Fleet, error) {
	ks, err := readKustomizations(ctx, source)
	if err != nil {
		return nil, err
	}

	included := map[string]bool{}

	for _, k := range ks {
		for _, d := range k.Dirs(k.dir) {
			included[path.Clean(d)] = true
		}
	}

	r := &resolver{
		source: source, kustomizations: ks, reaches: map[string]reach{},
	}

	byRoot := map[string]*Fleet{}

	var unreached []string

	for _, dir := range slices.Sorted(maps.Keys(ks)) {
		// A kustomization nothing includes is a node when it reaches Talos
		// documents. So a base whose last includer is gone, such as a shared
		// set of patches, is taken for a node when it sets machine.type, and
		// fails as one that sets none when it does not: the static reading
		// cannot tell a node from a base no node includes any longer.
		if included[dir] {
			continue
		}

		reached, err := r.resolve(ctx, dir)
		if err != nil {
			return nil, err
		}

		if !reached.talos {
			unreached = append(unreached, dir)

			continue
		}

		n, err := node(dir, reached.roles)
		if err != nil {
			return nil, err
		}

		rendered := path.Join(dir, renderedFromNode)
		if rendered == ".." || strings.HasPrefix(rendered, "../") {
			return nil, fmt.Errorf("%s: its rendered configuration, %s/%s, would be above the "+
				"workspace", dir, renderedFromNode, n.RenderedFile())
		}

		root := path.Dir(rendered)

		f, ok := byRoot[root]
		if !ok {
			f = &Fleet{Root: root}
			byRoot[root] = f
		}

		if i := slices.IndexFunc(f.Nodes, func(o Node) bool { return o.Name == n.Name }); i >= 0 {
			return nil, fmt.Errorf("%s and %s are both node %s of the fleet at %s, and would "+
				"render to one file", f.Nodes[i].Path, dir, n.Name, root)
		}

		f.Nodes = append(f.Nodes, n)
		f.Documents = append(f.Documents, reached.files...)
	}

	return sorted(byRoot, unreached), nil
}

// sorted returns the fleets of byRoot, by root, each with its nodes by role
// and name and its documents by path, and with each of unreached, the
// kustomizations no other includes and that are no node, that lies below it as
// unbuilt.
func sorted(byRoot map[string]*Fleet, unreached []string) []Fleet {
	for _, dir := range unreached {
		if f := within(byRoot, dir); f != nil {
			f.Unbuilt = append(f.Unbuilt, dir)
		}
	}

	fleets := make([]Fleet, 0, len(byRoot))
	for _, f := range byRoot {
		slices.SortFunc(f.Nodes, func(a, b Node) int {
			return strings.Compare(a.Role+"/"+a.Name, b.Role+"/"+b.Name)
		})
		slices.Sort(f.Documents)
		f.Documents = slices.Compact(f.Documents)
		fleets = append(fleets, *f)
	}

	slices.SortFunc(fleets, func(a, b Fleet) int { return strings.Compare(a.Root, b.Root) })

	return fleets
}

// within returns the fleet of byRoot, by its root, that dir lies below, the
// nearest when fleets nest, or nil when it lies below none, or only below one
// at the workspace's root.
func within(byRoot map[string]*Fleet, dir string) *Fleet {
	var nearest *Fleet

	for root, f := range byRoot {
		if root == workspaceRoot || !strings.HasPrefix(dir, root+"/") {
			continue
		}

		if nearest == nil || len(root) > len(nearest.Root) {
			nearest = f
		}
	}

	return nearest
}

// node returns the node whose kustomization is in dir, of the one role its
// configuration's machine.type sets among roles.
func node(dir string, roles []string) (Node, error) {
	roles = slices.Compact(slices.Sorted(slices.Values(roles)))

	switch len(roles) {
	case 0:
		return Node{}, fmt.Errorf("%s: it reaches Talos documents, but none sets machine.type, "+
			"which names the node's role", dir)
	case 1:
		return Node{Role: roles[0], Name: path.Base(dir), Path: dir}, nil
	}

	return Node{}, fmt.Errorf("%s: its documents set machine.type to each of %s",
		dir, strings.Join(roles, ", "))
}

// A located kustomization is a kustomization and its directory.
type located struct {
	kustomization.Kustomization

	dir string
}

// readKustomizations returns every kustomization of source, by its directory.
func readKustomizations(ctx context.Context, source tree.Tree) (map[string]*located, error) {
	patterns := make([]string, 0, len(kustomization.Files))
	for _, name := range kustomization.Files {
		patterns = append(patterns, "**/"+name)
	}

	found, err := source.Matching(ctx, patterns)
	if err != nil {
		return nil, fmt.Errorf("find kustomizations: %w", err)
	}

	ks := map[string]*located{}

	for _, file := range found {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		k, err := kustomization.Parse(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		dir := path.Dir(file)
		if _, ok := ks[dir]; ok {
			return nil, fmt.Errorf("%s: a second kustomization of %s", file, dir)
		}

		ks[dir] = &located{Kustomization: k, dir: dir}
	}

	return ks, nil
}

// A resolver follows kustomizations through their resources and components,
// remembering what each directory reaches.
type resolver struct {
	source         tree.Tree
	kustomizations map[string]*located
	reaches        map[string]reach
}

// A reach is what a kustomization reaches through its resources and
// components, transitively: whether a Talos document is among it, the machine
// types those documents set, and every YAML file it reaches as a resource,
// one that is no Talos document too.
type reach struct {
	talos bool
	roles []string
	files []string
}

// and returns what r and other reach together.
func (r reach) and(other reach) reach {
	return reach{
		talos: r.talos || other.talos,
		roles: slices.Concat(r.roles, other.roles),
		files: slices.Concat(r.files, other.files),
	}
}

// resolve returns what the kustomization in dir reaches. A directory it names
// that holds no kustomization is left to kustomize to refuse.
func (r *resolver) resolve(ctx context.Context, dir string) (reach, error) {
	return r.walk(ctx, dir, map[string]bool{})
}

// walk resolves dir, as resolve does, through the directories not in seen.
func (r *resolver) walk(
	ctx context.Context, dir string, seen map[string]bool,
) (reach, error) {
	if was, ok := r.reaches[dir]; ok {
		return was, nil
	}

	k, ok := r.kustomizations[dir]
	if !ok || seen[dir] {
		return reach{}, nil
	}

	seen[dir] = true

	var all reach

	for _, file := range resourceFiles(k) {
		contents, err := r.source.Contents(ctx, file)
		if err != nil {
			return reach{}, err
		}

		talos, roles := documents(contents)
		all = all.and(reach{talos: talos, roles: roles, files: []string{file}})
	}

	for _, d := range k.Dirs(dir) {
		sub, err := r.walk(ctx, path.Clean(d), seen)
		if err != nil {
			return reach{}, err
		}

		all = all.and(sub)
	}

	r.reaches[dir] = all

	return all, nil
}

// resourceFiles returns the YAML files k names among its resources, joined to
// its directory.
func resourceFiles(k *located) []string {
	var files []string

	for _, named := range k.Named(k.dir) {
		if (strings.HasSuffix(named, ".yaml") || strings.HasSuffix(named, ".yml")) &&
			!slices.Contains(k.Plugins(k.dir), named) {
			files = append(files, path.Clean(named))
		}
	}

	return files
}

// documents reports whether contents holds Talos documents, as Talos's
// configloader reads them, and the machine.type each legacy v1alpha1 document
// among them sets. A file it cannot read as Talos documents holds none.
func documents(contents string) (talos bool, types []string) {
	cfg, err := configloader.NewFromBytes([]byte(contents), configloader.WithNoValidation())
	if err != nil {
		return false, nil
	}

	for _, doc := range cfg.Documents() {
		if c, ok := doc.(*v1alpha1.Config); ok && c.MachineConfig != nil &&
			c.MachineConfig.MachineType != "" {
			types = append(types, c.MachineConfig.MachineType)
		}
	}

	return len(cfg.Documents()) > 0, types
}
