// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package clustertemplate finds and reads Omni cluster templates in this
// workspace, so that what makes a YAML file a template, and what a template
// holds, is stated once, here, for every check of a template.
//
// It is a plain Go package, not a Dagger module, like the workspace package of
// toolchains/dagger/dagger/pkg. Its types are the core API's, which every
// module's unified client bindings alias.
package clustertemplate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"
)

// File is an Omni cluster template: its path in the source and its contents.
type File struct {
	Path     string
	Contents string
}

// Find returns the Omni cluster templates in src: the YAML files no generator
// writes whose first document is a kind: Cluster with no apiVersion. They come
// in the order workspace.Authored lists them, the .yaml files and then the .yml.
func Find(ctx context.Context, src *core.Directory) ([]File, error) {
	var files []string
	for _, pattern := range []string{"**/*.yaml", "**/*.yml"} {
		matches, err := workspace.Authored(ctx, src, pattern)
		if err != nil {
			return nil, err
		}
		files = append(files, matches...)
	}
	var templates []File
	for _, f := range files {
		contents, err := src.File(f).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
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
