// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"

	"dagger/kustomize-transform/internal/dagger"
	"dagger/kustomize-transform/internal/dagger/clients/kustomize"
)

// example is a KRM function's example package, below its module's directory
// wherever the workspace keeps it, whose image is pinned by the
// digest its source builds.
const example = "examples/package/transformer.yaml"

// functionAnnotation is the annotation that tells kustomize how to run a KRM
// function: as a container, from its image.
const functionAnnotation = "config.kubernetes.io/function"

// examplesFiles is what Examples reads, the KRM functions' sources, their
// examples among them, and writes: the function annotation of each example.
var examplesFiles = declaration.Files{
	Inputs: []string{pins.Transformers},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/" + example},
		Part: declaration.Field("metadata", "annotations", functionAnnotation),
	}},
}

// Examples pins each KRM function's example package to its built digest.
//
// An example configures its function through its config API, so a function
// that serves none has none. Each example names its function's image in the
// registry its images are published to, and only the digest is written: the
// registry is the example's own. The build is reproducible, so the digest is
// known before the image is pushed, and the example names exactly what its
// source publishes. Its stale check fails when the source has changed the
// image.
// +generate
func (*KustomizeTransform) Examples(
	ctx context.Context,
	ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, examplesFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, examplesFiles)
	if err != nil {
		return nil, err
	}

	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return nil, err
	}

	source := src.Filter(dagger.DirectoryFilterOpts{Include: []string{
		"**/" + example,
	}})
	pinned := source

	for i := range found {
		f := &found[i]

		api, err := f.API(ctx)
		if err != nil {
			return nil, err
		}

		if api == "" {
			continue
		}

		modules, err := f.Modules(ctx)
		if err != nil {
			return nil, err
		}

		file := path.Join(modules[0], example)

		ok, err := source.Exists(ctx, file)
		if err != nil {
			return nil, err
		}

		if !ok {
			continue
		}

		contents, err := source.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		updated, err := pin(ctx, f, file, contents)
		if err != nil {
			return nil, err
		}

		pinned = pinned.WithNewFile(file, updated)
	}

	return pinned.Changes(source), nil
}

// pin returns contents, the function f's example file, with its image pinned
// to the digest f's source builds.
func pin(
	ctx context.Context, f *kustomize.KustomizeKrmFunction, file, contents string,
) (string, error) {
	fname, err := f.Name(ctx)
	if err != nil {
		return "", err
	}

	group, err := f.Group(ctx)
	if err != nil {
		return "", err
	}

	digest, err := f.Digest(ctx)
	if err != nil {
		return "", fmt.Errorf("%s: %w", fname, err)
	}

	pinned, err := withDigest(contents, group, digest)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}

	return pinned, nil
}

// withDigest returns contents, a KRM function's configuration, a resource of
// the config API whose group is group, with the container image of its
// function annotation pinned to digest, in place. The annotation is a literal
// block of YAML, so the image is replaced where it sits in that block, and the
// rest of the file stays as written.
func withDigest(contents, group, digest string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil {
		return "", fmt.Errorf("read the configuration: %w", err)
	}

	if version := lookup(&doc, "apiVersion"); version == nil ||
		!strings.HasPrefix(version.Value, group+"/") {
		return "", fmt.Errorf("is no resource of the %s config API", group)
	}

	annotation := lookup(&doc, "metadata", "annotations", functionAnnotation)
	if annotation == nil || annotation.Kind != yaml.ScalarNode ||
		annotation.Style != yaml.LiteralStyle {
		return "", fmt.Errorf("no %s annotation written as a literal block", functionAnnotation)
	}

	var spec yaml.Node
	if err := yaml.Unmarshal([]byte(annotation.Value), &spec); err != nil {
		return "", fmt.Errorf("parse %s: %w", functionAnnotation, err)
	}

	node := lookup(&spec, "container", "image")
	if node == nil || node.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%s names no container image", functionAnnotation)
	}

	ref, err := name.ParseReference(node.Value)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", node.Value, err)
	}

	written := *node
	written.Value = ref.Context().Digest(digest).String()
	old, okOld := inplace.Scalar(node)

	repl, okNew := inplace.Scalar(&written)
	if !okOld || !okNew {
		return "", fmt.Errorf("line %d: the image does not fit on its line", annotation.Line+node.Line)
	}
	// A literal block's text starts on the line after its indicator, at the
	// indentation of that line.
	lines := strings.Split(contents, "\n")
	if annotation.Line >= len(lines) {
		return "", fmt.Errorf("%s is empty", functionAnnotation)
	}

	first := lines[annotation.Line]
	indent := len(first) - len(strings.TrimLeft(first, " "))

	out, ok := inplace.Replace(contents, []inplace.Replacement{{
		Line: annotation.Line + node.Line, Column: indent + node.Column, Old: old, New: repl,
	}})
	if !ok {
		return "", errors.New("the image is not where it was read")
	}

	return out, nil
}

// lookup returns the node in doc at the path of mapping keys that keys names,
// or nil.
func lookup(doc *yaml.Node, keys ...string) *yaml.Node {
	node := doc
	if node.Kind == yaml.DocumentNode && len(node.Content) == 1 {
		node = node.Content[0]
	}

	for _, key := range keys {
		if node.Kind != yaml.MappingNode {
			return nil
		}

		var next *yaml.Node

		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == key {
				next = node.Content[i+1]
			}
		}

		if next == nil {
			return nil
		}

		node = next
	}

	return node
}
