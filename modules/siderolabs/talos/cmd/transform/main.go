// Package main is a Dagger module that renders Talos fleets, trees of Talos
// machine configuration documents composed with kustomize, one overlay per
// node, and keeps them in step with the pinned Talos.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"go.yaml.in/yaml/v3"
	"sigs.k8s.io/kustomize/kyaml/kio"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"dagger.io/dagger/core"

	"dagger/talos-transform/internal/dagger"
	"dagger/talos-transform/internal/dagger/clients/kustomize"
)

// mount is where a fleet is mounted for kustomize.
const mount = "/mnt"

// TalosTransform renders Talos fleets.
type TalosTransform struct {
	// Clusters are the patterns of the files that pin each cluster.
	Clusters []string // +private
}

// New returns a TalosTransform for the clusters whose files clusters names.
func New(
	// The files that pin each cluster's Talos and Kubernetes, one pattern a cluster, as
	// "clusters/first/**". The update policy then holds each to the Kubernetes its own
	// Talos supports.
	// +optional
	clusters []string,
) *TalosTransform {
	return &TalosTransform{Clusters: clusters}
}

// renderFiles is what Render reads, what the workspace's kustomizations build
// from, and writes: each fleet's rendered directory, which is where a node's
// configuration goes, rendered/<role>/<node>.yaml three directories above its
// kustomization, fixed until a generator's outputs can follow a consumer's
// setting (#504), when the location becomes the consumer's to declare.
var renderFiles = declaration.Files{
	Inputs: []string{kustomization.References},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{"**/" + fleet.Rendered + "/**"},
	}},
}

// Render writes each node's configuration for every Talos fleet in the workspace.
//
// One machine configuration patch per node, for talosctl gen config
// --config-patch or talosctl apply-config. A node is a kustomization no other
// includes whose resources and components reach Talos documents, wherever it
// is; its role, controlplane or worker, is the machine.type they set, and its
// name its directory's. Its configuration goes to rendered/<role>/<node>.yaml
// three directories above it, and the nodes that render there are a fleet.
//
// Talos documents have no metadata.name, and kustomize needs one to load a
// resource. So each document gets one, from its kind and its own name field,
// only for the build: the files keep Talos's shape, and the names are stripped
// from the output. The v1alpha1 document that sets machine.type has no kind
// either, and gets one the same way. Its stale check fails when a rendered file is out of date.
// +generate
func (*TalosTransform) Render(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, renderFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, renderFiles)
	if err != nil {
		return nil, err
	}

	all, err := fleets(ctx, src)
	if err != nil {
		return nil, err
	}

	out := src
	for _, f := range all {
		dir, err := render(ctx, src, &f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Root, err)
		}

		out = out.
			WithoutDirectory(f.RenderedDir()).
			WithDirectory(f.RenderedDir(), dir)
	}

	return out.Changes(src), nil
}

// fleets returns the Talos fleets in src, as fleet.Find does, failing when a
// node's role is not one talosctl gen config writes a configuration for.
func fleets(ctx context.Context, src *dagger.Directory) ([]fleet.Fleet, error) {
	all, err := fleet.Find(ctx, src)
	if err != nil {
		return nil, err
	}

	for _, f := range all {
		for _, n := range f.Nodes {
			if !slices.Contains(fleet.Roles, n.Role) {
				return nil, fmt.Errorf("%s: role %q is neither controlplane nor worker",
					n.Path, n.Role)
			}
		}
	}

	return all, nil
}

// render returns the rendered directory of fleet f: one file per node.
func render(ctx context.Context, src *dagger.Directory, f *fleet.Fleet) (*dagger.Directory, error) {
	dirs, err := closure(ctx, src, f.Root)
	if err != nil {
		return nil, err
	}

	tree := core.NewDirectory()

	for _, d := range dirs {
		named, err := withNames(ctx, src.Directory(d), below(d, f.Documents))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d, err)
		}

		tree = tree.WithDirectory(d, named)
	}

	ctr := kustomize.New().Ctr().
		WithMountedDirectory(mount, tree).
		WithWorkdir(pathpkg.Join(mount, f.Root))
	dir := core.NewDirectory()

	for _, n := range f.Nodes {
		built, err := ctr.
			WithExec([]string{"build", pathpkg.Join(mount, n.Path)},
				dagger.ContainerWithExecOpts{UseEntrypoint: true}).
			Stdout(ctx)
		if err != nil {
			return nil, fmt.Errorf("kustomize build %s: %w", n.Path, err)
		}

		stripped, err := stripNames(built)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n.Path, err)
		}

		dir = dir.WithNewFile(n.RenderedFile(), fleet.RenderedHeader(n.Path)+stripped)
	}

	return dir, nil
}

// closure returns the fleet's root and every directory outside it that its
// kustomizations reference, transitively, such as a base of patches that
// several fleets and cluster templates share. Only those are named and mounted
// for kustomize, at their paths in src: naming every YAML file in the
// workspace would reach files that are not Talos documents.
func closure(ctx context.Context, src *dagger.Directory, root string) ([]string, error) {
	dirs := []string{root}
	for i := 0; i < len(dirs); i++ {
		var files []string

		for _, name := range kustomization.Files {
			found, err := src.Directory(dirs[i]).Glob(ctx, "**/"+name)
			if err != nil {
				return nil, fmt.Errorf("find kustomizations in %s: %w", dirs[i], err)
			}

			files = append(files, found...)
		}

		for _, file := range files {
			file = pathpkg.Join(dirs[i], file)

			contents, err := src.File(file).Contents(ctx)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}

			k, err := kustomization.Parse(contents)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}

			for _, ref := range k.Dirs(pathpkg.Dir(file)) {
				if !slices.ContainsFunc(dirs, func(d string) bool {
					rel, err := filepath.Rel(d, ref)

					return err == nil && filepath.IsLocal(rel)
				}) {
					dirs = append(dirs, ref)
				}
			}
		}
	}

	return dirs, nil
}

// withNames returns root with a metadata.name in every Talos document, as
// fleet.Document tells them from kustomizations and schematics, so
// kustomize can load it, and an apiVersion and a kind in the one that has none:
// the document's kind, and its own name after a dot
// when it has one, as LinkConfig and UserVolumeConfig do. That is the identity
// Talos merges documents by, so a name kustomize finds twice is a document
// Talos would also reject twice. The rendered directory is left out.
//
// It fails on one of documents, those a node reaches, that it cannot name. Any
// other file, such as a Kubernetes manifest of a kustomization no node builds
// on, is then left as it is; it is still named when it can be, since it may be
// a patch, which kustomize matches to its document by name.
func withNames(
	ctx context.Context, root *dagger.Directory, documents []string,
) (*dagger.Directory, error) {
	root = root.WithoutDirectory(fleet.Rendered)

	files, err := root.Glob(ctx, "**/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("find YAML files: %w", err)
	}

	for _, file := range files {
		contents, err := root.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		if !fleet.Document(file, contents) {
			continue
		}

		named, err := mapDocuments(contents, addName)
		if err != nil && !slices.Contains(documents, file) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		root = root.WithNewFile(file, named)
	}

	return root, nil
}

// below returns those of files that lie in dir, relative to it.
func below(dir string, files []string) []string {
	var in []string

	for _, file := range files {
		if rel, err := filepath.Rel(dir, file); err == nil && filepath.IsLocal(rel) {
			in = append(in, rel)
		}
	}

	return in
}

// legacy is the version of Talos's one document that has no kind, which it
// states in its version field, and the apiVersion and kind the document has for
// the build. No document that has a kind has this one.
const legacy = "v1alpha1"

// legacyVersion is the field in which that document states its version.
const legacyVersion = "version"

// addName gives doc a metadata.name from its kind and name. The document that
// has no kind, which sets a node's role, gets an apiVersion and a kind too,
// since kustomize loads none without.
func addName(doc *kyaml.RNode) error {
	kind := doc.GetKind()

	if version := doc.Field(legacyVersion); kind == "" && version != nil &&
		version.Value.YNode().Value == legacy {
		kind = legacy
		doc.SetApiVersion(legacy)
		doc.SetKind(legacy)
	}

	if kind == "" {
		return errors.New("a document has no kind")
	}

	if doc.Field(kyaml.MetadataField) != nil {
		return fmt.Errorf("%s already has metadata, which Talos documents do not", kind)
	}

	id := kind
	if name := doc.Field(kyaml.NameField); name != nil && name.Value.YNode().Kind == yaml.ScalarNode &&
		name.Value.YNode().Value != "" {
		id += "." + name.Value.YNode().Value
	}

	if err := doc.SetName(id); err != nil {
		return fmt.Errorf("name it %s: %w", id, err)
	}

	return nil
}

// stripNames removes what withNames added from every document kustomize built,
// and puts apiVersion, kind and name first again, or the version of a document
// that has no kind, as Talos writes them; kustomize sorts every key.
func stripNames(built string) (string, error) {
	return mapDocuments(built, func(rn *kyaml.RNode) error {
		if rn.Field(kyaml.MetadataField) == nil {
			return errors.New("a built document has no metadata")
		}

		added := []string{kyaml.MetadataField}
		first := []string{"name", "kind", "apiVersion"}

		if rn.GetKind() == legacy {
			added = append(added, kyaml.KindField, kyaml.APIVersionField)
			first = []string{legacyVersion}
		}

		for _, field := range added {
			if err := rn.PipeE(kyaml.Clear(field)); err != nil {
				return fmt.Errorf("clear %s: %w", field, err)
			}
		}

		doc := rn.YNode()
		for _, key := range first {
			j := slices.IndexFunc(doc.Content, func(n *yaml.Node) bool { return n.Value == key })
			if j < 0 || j%2 != 0 {
				continue
			}

			pair := slices.Clone(doc.Content[j : j+2])
			doc.Content = slices.Insert(slices.Delete(doc.Content, j, j+2), 0, pair...)
		}

		return nil
	})
}

// mapDocuments applies fn to each mapping document in contents and returns
// them written back as kyaml writes them, the workspace's YAML style, separated
// by ---.
func mapDocuments(contents string, fn func(*kyaml.RNode) error) (string, error) {
	docs, err := (&kio.ByteReader{
		Reader:                strings.NewReader(contents),
		OmitReaderAnnotations: true,
		DisableUnwrapping:     true,
	}).Read()
	if err != nil {
		return "", fmt.Errorf("read the documents: %w", err)
	}

	for _, doc := range docs {
		if doc.YNode().Kind != yaml.MappingNode {
			return "", errors.New("a document is not a mapping")
		}

		if err := fn(doc); err != nil {
			return "", err
		}
	}

	var out bytes.Buffer
	if err := (kio.ByteWriter{Writer: &out}).Write(docs); err != nil {
		return "", fmt.Errorf("write the documents: %w", err)
	}

	return out.String(), nil
}
