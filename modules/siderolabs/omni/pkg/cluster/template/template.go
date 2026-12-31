// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package template finds and reads Omni cluster templates in this
// workspace, so that what makes a YAML file a template, and what a template
// holds, is stated once, here, for every check of a template.
//
// It is a Go package, not a Dagger module, like the declaration package of
// modules/khrisrichardson/khres/engine. Its types are the core API's, which every
// module's unified client bindings alias.
package template

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	pathpkg "path"
	"slices"

	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Files stands, among the patterns a Files reads, for the workspace's Omni
// cluster templates, among the YAML no generator writes, and the patch files
// they name.
const Files = "omni:templates"

// Templates are the workspace's Omni cluster templates, as a collection: each
// among the YAML no generator writes, keyed by its path and reading itself and
// the patch files it names.
const Templates = "omni:cluster-templates"

//nolint:gochecknoinits // an owner registers its stand-ins in init, as a database/sql driver does
func init() {
	from := slices.Concat(declaration.YAMLFiles, []string{declaration.AttributesFiles})

	discovery.Register(&discovery.Discovery{StandsIn: Files, From: from, Find: files})
	discovery.Register(&discovery.Discovery{
		StandsIn: Templates,
		From:     from,
		Within:   []string{Files, declaration.AttributesFiles},
		Items:    items,
	})
}

// files returns the patterns of the Omni cluster templates of source, among
// the YAML no generator writes, and of the patch files each names.
func files(ctx context.Context, source tree.Tree) ([]string, error) {
	templates, err := items(ctx, source)
	if err != nil {
		return nil, err
	}

	out := slices.Concat(slices.Collect(maps.Values(templates))...)
	slices.Sort(out)

	return slices.Compact(out), nil
}

// items returns the Omni cluster templates of source, among the YAML no
// generator writes, each by its path, with it and the patch files it names.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	paths, err := attributes.AuthoredYAMLIn(ctx, source)
	if err != nil {
		return nil, err
	}

	templates, err := templatesIn(ctx, source, paths)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(templates))

	for _, f := range templates {
		t, err := Parse(f.Contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}

		out[f.Path] = tree.EachExactly(append([]string{f.Path}, t.PatchFiles(f.Path)...))
	}

	return out, nil
}

// File is an Omni cluster template: its path in the source and its contents.
type File struct {
	Path     string
	Contents string
}

// Find returns the Omni cluster templates among the files of src at paths:
// those whose first document is a kind: Cluster with no apiVersion, in the
// order of paths.
func Find(ctx context.Context, src *core.Directory, paths []string) ([]File, error) {
	return templatesIn(ctx, directory.Tree{Directory: src}, paths)
}

// templatesIn returns the Omni cluster templates among the files of source at
// paths, as Find does.
func templatesIn(ctx context.Context, source tree.Tree, paths []string) ([]File, error) {
	var templates []File

	for _, f := range paths {
		contents, err := source.Contents(ctx, f)
		if err != nil {
			return nil, err
		}

		if IsTemplate(contents) {
			templates = append(templates, File{Path: f, Contents: contents})
		}
	}

	return templates, nil
}

// IsTemplate reports whether contents is an Omni cluster template: its first
// document is a kind: Cluster with no apiVersion, which no Kubernetes or Talos
// document is.
func IsTemplate(contents string) bool {
	var head document

	err := yaml.NewDecoder(bytes.NewBufferString(contents)).Decode(&head)
	if err != nil && !errors.Is(err, io.EOF) {
		// Not every YAML file is a single mapping; such a file is not a
		// template.
		return false
	}

	return head.isCluster()
}

// ErrNotTemplate is what Parse returns for YAML that is not an Omni cluster
// template.
var ErrNotTemplate = errors.New("not an Omni cluster template")

// Patch is a config patch in an Omni cluster template: a file, relative to the
// template, or inline YAML.
type Patch struct {
	Name   string    `yaml:"name"`
	File   string    `yaml:"file"`
	Inline yaml.Node `yaml:"inline"`
}

// Template is an Omni cluster template: its cluster's name and versions, and
// its patches by the document that applies them.
type Template struct {
	Name       string
	Kubernetes string
	Talos      string
	// Cluster holds the Cluster document's patches, which every machine gets.
	Cluster []Patch
	// ControlPlane and Workers hold the patches of those documents.
	ControlPlane []Patch
	Workers      []Patch
	// MachinePatches reports whether a Machine document has patches of its own.
	MachinePatches bool
	// Machines are the machines the ControlPlane and Workers documents name,
	// the control plane's first.
	Machines []string
}

// PatchFiles returns the files the patches of t name, which a template at path
// names relative to its own directory.
func (t *Template) PatchFiles(path string) []string {
	var out []string

	patches := slices.Concat(t.Cluster, t.ControlPlane, t.Workers)
	for i := range patches {
		if patches[i].File != "" {
			out = append(out, pathpkg.Join(pathpkg.Dir(path), patches[i].File))
		}
	}

	return out
}

// document is one document of an Omni cluster template.
type document struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Name       string `yaml:"name"`
	Kubernetes struct {
		Version string `yaml:"version"`
	} `yaml:"kubernetes"`
	Talos struct {
		Version string `yaml:"version"`
	} `yaml:"talos"`
	Patches  []Patch  `yaml:"patches"`
	Machines []string `yaml:"machines"`
}

// isCluster reports whether d opens a template: a kind: Cluster with no
// apiVersion.
func (d *document) isCluster() bool { return d.Kind == "Cluster" && d.APIVersion == "" }

// Parse returns the template in contents, or ErrNotTemplate.
func Parse(contents string) (*Template, error) {
	dec := yaml.NewDecoder(bytes.NewBufferString(contents))

	var t *Template

	for i := 0; ; i++ {
		var doc document

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			if t == nil {
				return nil, ErrNotTemplate
			}

			return t, nil
		}

		if err != nil {
			if i == 0 {
				// Not every YAML file is a sequence of mappings; such a file
				// is not a template.
				return nil, ErrNotTemplate
			}

			return nil, fmt.Errorf("document %d: %w", i+1, err)
		}

		if i == 0 {
			if !doc.isCluster() {
				return nil, ErrNotTemplate
			}

			t = &Template{
				Name:       doc.Name,
				Kubernetes: doc.Kubernetes.Version,
				Talos:      doc.Talos.Version,
				Cluster:    doc.Patches,
			}

			continue
		}

		switch doc.Kind {
		case "ControlPlane":
			t.ControlPlane = append(t.ControlPlane, doc.Patches...)
			t.Machines = append(doc.Machines, t.Machines...)
		case "Workers":
			t.Workers = append(t.Workers, doc.Patches...)
			t.Machines = append(t.Machines, doc.Machines...)
		case "Machine":
			t.MachinePatches = t.MachinePatches || len(doc.Patches) > 0
		}
	}
}
