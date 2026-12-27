// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	pathpkg "path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/semver"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	gitv1 "github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/pkg/repository/url"
	registryv1 "github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"
	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"

	"dagger.io/dagger/core"

	"dagger/talos-transform/internal/dagger"
	gotool "dagger/talos-transform/internal/dagger/clients/golang"
)

const (
	// kubernetesRepo is the repository a Kubernetes Transformer tracks.
	kubernetesRepo = "https://github.com/kubernetes/kubernetes.git"
	// kubernetesPath is the owner and name of kubernetesRepo, which every URL
	// of it spells, in some letter case.
	kubernetesPath = "kubernetes/kubernetes"
	// gitTransformer is the apiVersion of a Git Transformer.
	gitTransformer = gitv1.Group + "/" + gitv1.Version
	// imageTransformer is the apiVersion of an image Transformer.
	imageTransformer = registryv1.Group + "/" + registryv1.Version
	// imagesFile holds, beside the Kubernetes Transformer, the Transformers of
	// the images that follow it.
	imagesFile = "kubernetes-images.yaml"
)

// isKubernetes reports whether remote names kubernetesRepo, as the Git Transformer
// matches a Transformer's repository to its setter: by their normalized URLs.
func isKubernetes(remote string) bool {
	return url.NormalizeURL(remote) == url.NormalizeURL(kubernetesRepo)
}

// kubernetesFiles is what Kubernetes reads, the pins that name Talos, the
// Kubernetes Transformers, and .gitattributes, which says which are generated,
// and writes: their SemVer constraints, and the Transformers of the images.
var kubernetesFiles = declaration.Files{
	Inputs: slices.Concat(khrespins.Patterns, []string{releases.Files, declaration.AttributesFiles}),
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Paths: declaration.YAMLFiles,
			Part: declaration.Field("spec", "policy", "semver", "constraints"),
		},
		{Kind: declaration.Exclusive, Paths: []string{"**/" + imagesFile}},
	},
}

// Kubernetes caps each Kubernetes Transformer, and the images following it, at what Talos supports.
//
// The pinned Talos releases are the values of the pins, in YAML and Go, that name
// the Talos repository, or, where there are none, the release of the talosctl
// binary they pin. Each release's own compatibility package says which Kubernetes
// versions it supports (see talos/pkg/compat). Every Git Transformer of
// kubernetes/kubernetes gets the versions all of them support as its SemVer
// constraint, written in place, so a Talos upgrade moves the cap with it and
// nobody copies Talos's table by hand.
//
// Each release's own configuration generator also says which images a node of
// it runs at the Kubernetes version, such as registry.k8s.io/kube-apiserver.
// Beside the Transformer named by the Kubernetes repository, it writes
// kubernetes-images.yaml: an image Transformer for each, whose gitRef names
// that Transformer, so each image is capped at the Kubernetes version it
// resolves. Its stale check fails when a constraint or an image differs from
// what Talos says.
// +generate
func (*TalosTransform) Kubernetes(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, kubernetesFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, kubernetesFiles)
	if err != nil {
		return nil, err
	}

	tags, err := talosTags(ctx, src)
	if err != nil {
		return nil, err
	}

	if len(tags) == 0 {
		return src.Changes(src), nil
	}

	constraint, images, err := supported(ctx, tags)
	if err != nil {
		return nil, err
	}

	files, err := kubernetesTransformers(ctx, src)
	if err != nil {
		return nil, err
	}

	out := src

	var owner, gitRef string

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		capped, err := withConstraint(contents, constraint)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithNewFile(file, capped)

		names, err := followed(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		for _, name := range names {
			if gitRef != "" {
				return nil, fmt.Errorf("images follow one Kubernetes Transformer, but %s in %s "+
					"and %s in %s are both named by the repository", gitRef, owner, name, file)
			}

			owner, gitRef = file, name
		}
	}

	return withImages(ctx, src, out, owner, gitRef, images)
}

// withImages returns the changes from src to out with the Transformers of images,
// whose gitRef is gitRef, written to kubernetes-images.yaml beside owner, and any
// other kubernetes-images.yaml removed. With no gitRef, every one is removed.
func withImages(
	ctx context.Context, src, out *dagger.Directory, owner, gitRef string, images []string,
) (*dagger.Changeset, error) {
	target := ""
	if gitRef != "" {
		target = pathpkg.Join(pathpkg.Dir(owner), imagesFile)
		out = out.WithNewFile(target, imageTransformers(gitRef, images))
	}

	existing, err := src.Glob(ctx, "**/"+imagesFile)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", imagesFile, err)
	}

	for _, file := range existing {
		if file != target {
			out = out.WithoutFile(file)
		}
	}

	return out.Changes(src), nil
}

// talosTags returns the Talos releases the pins in src name, sorted.
func talosTags(ctx context.Context, src *dagger.Directory) ([]string, error) {
	pins, err := releases.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	return releases.Of(pins), nil
}

// supported returns the SemVer constraint of the Kubernetes versions every Talos
// release of tags supports: the newest of their minimums up to the oldest of their
// bounds, which each release's newest version stays below. It also returns every
// image any of them runs at the Kubernetes version, sorted.
func supported(ctx context.Context, tags []string) (constraint string, images []string, err error) {
	var lo, hi string

	for _, tag := range tags {
		oldest, bound, runs, err := kubernetesRelease(ctx, tag)
		if err != nil {
			return "", nil, fmt.Errorf("release %s of Talos: %w", tag, err)
		}

		for _, image := range runs {
			if !slices.Contains(images, image) {
				images = append(images, image)
			}
		}

		if lo == "" || semver.Compare("v"+oldest, "v"+lo) > 0 {
			lo = oldest
		}

		if hi == "" || semver.Compare("v"+bound, "v"+hi) < 0 {
			hi = bound
		}
	}

	if semver.Compare("v"+lo, "v"+hi) >= 0 {
		return "", nil, fmt.Errorf("releases %s of Talos support no Kubernetes version in common",
			strings.Join(tags, ", "))
	}

	slices.Sort(images)

	return ">= " + lo + ", < " + hi, images, nil
}

// kubernetesRelease asks Talos release tag, with its own packages, for the oldest
// Kubernetes version it supports, the bound its newest stays below, and the images
// a node of it runs at the Kubernetes version.
func kubernetesRelease(
	ctx context.Context, tag string,
) (oldest, bound string, images []string, err error) {
	program, err := compat.KubernetesProgram(tag)
	if err != nil {
		return "", "", nil, err
	}

	tree := core.Git(compat.Repo).Tag(tag).Tree().
		WithNewFile(pathpkg.Join(compat.Machinery, compat.Dir, "main.go"), program)
	bin := pathpkg.Join("/out", pathpkg.Base(compat.Dir))

	out, err := gotool.New(gotool.GolangOpts{Source: tree}).
		WithWorkDir(compat.Machinery).
		Build().
		WithExec([]string{"-o", bin, "./" + compat.Dir}).
		Container().
		WithExec([]string{bin}).
		Stdout(ctx)
	if err != nil {
		return "", "", nil, declaration.Explain(err)
	}

	return parseRelease(out)
}

// parseRelease reads what compat.KubernetesProgram prints: two versions on the
// first line, then one image a line, of which there is at least one.
func parseRelease(out string) (oldest, bound string, images []string, err error) {
	first, rest, _ := strings.Cut(out, "\n")

	fields := strings.Fields(first)
	if len(fields) != 2 || !semver.IsValid("v"+fields[0]) || !semver.IsValid("v"+fields[1]) {
		return "", "", nil, fmt.Errorf("its compatibility package answered %q, not two versions", first)
	}

	images = strings.Fields(rest)
	if len(images) == 0 {
		return "", "", nil, errors.New(
			"its configuration generator tags no image with the Kubernetes version")
	}

	return fields[0], fields[1], images, nil
}

// followed returns the names of the Git Transformers in a YAML file that are named
// by the Kubernetes repository itself, not by it with a qualifier: the Transformer
// the images of Kubernetes follow.
func followed(contents string) ([]string, error) {
	var names []string

	for rn, err := range gitTransformers(contents) {
		if err != nil {
			return nil, err
		}

		name := rn.GetName()
		if isKubernetes(name) && !strings.Contains(name, "?") {
			names = append(names, name)
		}
	}

	return names, nil
}

// gitTransformers yields each Git Transformer of a YAML file, decoded from the
// whole file, so each node keeps its line and column in contents and a scalar
// of it can be replaced in place.
func gitTransformers(contents string) iter.Seq2[*kyaml.RNode, error] {
	return func(yield func(*kyaml.RNode, error) bool) {
		dec := yaml.NewDecoder(strings.NewReader(contents))

		for {
			var doc yaml.Node

			err := dec.Decode(&doc)
			if errors.Is(err, io.EOF) {
				return
			}

			if err != nil {
				yield(nil, err)

				return
			}

			if len(doc.Content) == 0 {
				continue
			}

			rn := kyaml.NewRNode(&doc)
			if rn.GetApiVersion() != gitTransformer || rn.GetKind() != gitv1.KindTransformer {
				continue
			}

			if !yield(rn, nil) {
				return
			}
		}
	}
}

// imageTransformers returns kubernetes-images.yaml: an image Transformer for each
// of images, whose gitRef caps it at the version of the Git Transformer gitRef.
func imageTransformers(gitRef string, images []string) string {
	var b strings.Builder
	b.WriteString(`# Code generated by talos-transform/kubernetes. DO NOT EDIT.
#
# The images a Talos node runs at its Kubernetes version, as each pinned Talos
# release's own configuration generator names them. Each is capped at the
# Kubernetes version its gitRef resolves and pinned by tag and digest, since a
# node pulls by digest only what it is told to.
`)

	for i, image := range images {
		if i > 0 {
			b.WriteString("---\n")
		}

		fmt.Fprintf(&b, "apiVersion: %s\nkind: %s\nmetadata:\n  name: %s\nspec:\n  gitRef: %s\n",
			imageTransformer, registryv1.KindTransformer, image, gitRef)
	}

	return b.String()
}

// kubernetesTransformers returns the authored YAML files that may name the
// Kubernetes repository, which hold the Kubernetes Transformers; withConstraint
// tells which documents of them do.
func kubernetesTransformers(ctx context.Context, src *dagger.Directory) ([]string, error) {
	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return nil, err
	}

	hits, err := authored.Search(ctx, kubernetesPath, dagger.DirectorySearchOpts{
		Globs: []string{"**/*.yaml"}, Literal: true, Insensitive: true,
	})
	if err != nil {
		return nil, fmt.Errorf("find Kubernetes Transformers: %w", err)
	}

	var files []string

	for i := range hits {
		file, err := hits[i].FilePath(ctx)
		if err != nil {
			return nil, err
		}

		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}

	slices.Sort(files)

	return files, nil
}

// withConstraint returns a YAML file with the SemVer constraint of every Git
// Transformer of the Kubernetes repository in it set to constraint, in place, in
// the scalar's own style. A Kubernetes Transformer without a SemVer constraint
// fails: it would track Kubernetes past what Talos supports.
func withConstraint(contents, constraint string) (string, error) {
	var rs []inplace.Replacement

	for rn, err := range gitTransformers(contents) {
		if err != nil {
			return "", err
		}

		remote, err := repository(rn)
		if err != nil {
			return "", err
		}

		if !isKubernetes(remote) {
			continue
		}

		found, err := rn.Pipe(kyaml.Lookup("spec", "policy", "semver", "constraints"))
		if err != nil || found == nil || found.YNode().Kind != yaml.ScalarNode {
			return "", errors.New("a Kubernetes Transformer sets no spec.policy.semver.constraints")
		}

		node := found.YNode()
		written := *node
		written.Value = constraint
		old, okOld := inplace.Scalar(node)

		repl, okNew := inplace.Scalar(&written)
		if !okOld || !okNew {
			return "", fmt.Errorf("line %d: the constraint does not fit on its line", node.Line)
		}

		rs = append(rs, inplace.Replacement{Line: node.Line, Column: node.Column, Old: old, New: repl})
	}

	out, ok := inplace.Replace(contents, rs)
	if !ok {
		return "", errors.New("the constraint is not where it was read")
	}

	return out, nil
}

// repository returns the URL a Git Transformer reads, as the Transformer
// defaults it: its spec.gitRepository.url, or else its name.
func repository(transformer *kyaml.RNode) (string, error) {
	var t gitv1.Transformer
	if err := transformer.YNode().Decode(&t); err != nil {
		return "", fmt.Errorf("decode Git Transformer %s: %w", transformer.GetName(), err)
	}

	if err := t.Default(); err != nil {
		return "", fmt.Errorf("default Git Transformer %s: %w", transformer.GetName(), err)
	}

	return t.Spec.GitRepository.URL, nil
}
