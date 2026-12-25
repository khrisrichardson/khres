// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/internal/dagger"
	"dagger/generate/tools"
)

// withBranchTransformer returns src with the Transformer that moves t's pin
// along its branch, for a module built from a branch: unbound, its setter would
// be moved to the repository's newest release tag. It goes where
// branchTransformerFile says, among src's hand-written files.
func withBranchTransformer(
	ctx context.Context, src *dagger.Directory, t *tools.Tool, file string,
) (*dagger.Directory, error) {
	if t.Branch == "" {
		return src, nil
	}

	contents, err := tools.Render("branch-transformer.yaml.tmpl", t)
	if err != nil {
		return nil, err
	}

	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return nil, err
	}

	target, existing, err := branchTransformerFile(
		ctx, directory.Tree{Directory: authored}, t.Project, contents, file)
	if err != nil {
		return nil, err
	}

	if existing == "" {
		return src.WithNewFile(target, contents), nil
	}

	added, err := withDocument(existing, sourceSetter(t.Repo), contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", target, err)
	}

	return src.WithNewFile(target, added), nil
}

// branchTransformerFile returns the file that contents, a branch Transformer,
// goes in, and what the file already holds. The Transformer is found by what
// it is, the apiVersion and kind contents has, in any YAML file of source: the
// one file of project that holds Transformers of that kind gets it as another
// document, and a project with none gets it in file, a YAML file relative to
// project that the caller supplies. It fails when source already declares a
// Transformer of its name, and when several files of project hold its kind,
// since by kind alone none of them is the one to add to.
func branchTransformerFile(
	ctx context.Context, source tree.Tree, project, contents, file string,
) (target, existing string, err error) {
	resource, err := kyaml.Parse(contents)
	if err != nil {
		return "", "", fmt.Errorf("parse the branch Transformer: %w", err)
	}

	apiVersion, kind, name := resource.GetApiVersion(), resource.GetKind(), resource.GetName()

	found, err := khrespins.Resources(ctx, source, apiVersion, kind)
	if err != nil {
		return "", "", err
	}

	var files []string

	for _, r := range found {
		if r.Node.GetName() == name {
			return "", "", fmt.Errorf("%s already declares a %s of %s", r.File, kind, name)
		}

		if strings.HasPrefix(r.File, project+"/") && !slices.Contains(files, r.File) {
			files = append(files, r.File)
		}
	}

	switch len(files) {
	case 0:
		return newTransformerFile(project, file, apiVersion, kind)
	case 1:
		existing, err = source.Contents(ctx, files[0])

		return files[0], existing, err
	default:
		return "", "", fmt.Errorf("%s each hold a %s %s, where one may: by its kind alone, "+
			"none of them is the one to add the %s of %s to", strings.Join(files, ", "),
			apiVersion, kind, kind, name)
	}
}

// newTransformerFile returns file, relative to project, as the path of a
// new file of Transformers of apiVersion and kind: a YAML file in project, so
// the Transformers are found again by their kind.
func newTransformerFile(
	project, file, apiVersion, kind string,
) (target, existing string, err error) {
	if file == "" {
		return "", "", fmt.Errorf("no YAML file of %s holds a %s %s to add the branch's to: "+
			"pass transformer-file, a YAML file in the project to write it to",
			project, apiVersion, kind)
	}

	clean := path.Clean(file)
	if !filepath.IsLocal(clean) {
		return "", "", fmt.Errorf("transformer-file %q: want a path inside the project", file)
	}

	if ext := path.Ext(clean); ext != ".yaml" && ext != ".yml" {
		return "", "", fmt.Errorf("transformer-file %q: want a YAML file, "+
			"in which the Transformer is found by its kind", file)
	}

	return path.Join(project, clean), "", nil
}
