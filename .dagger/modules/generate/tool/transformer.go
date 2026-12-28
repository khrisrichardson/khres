// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tool

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/tools"
)

// branched returns the edit that writes the Transformer that moves t's pin along
// its branch, for a module built from a branch: unbound, its setter would be moved
// to the repository's newest release tag. It goes where branchTransformerFile says,
// among src's hand-written files. Any other module needs none.
func branched(ctx context.Context, src tree.Tree, t *tools.Tool, file string) (tree.Edits, error) {
	if t.Branch == "" {
		return nil, nil
	}

	contents, err := tools.Render("branch-transformer.yaml.tmpl", t)
	if err != nil {
		return nil, err
	}

	target, existing, err := branchTransformerFile(ctx, src, t.Project, contents, file)
	if err != nil {
		return nil, err
	}

	if existing != "" {
		contents, err = withDocument(existing, record.SourceSetter(t.Repo), contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", target, err)
		}
	}

	return tree.Edits{tree.Write(target, contents)}, nil
}

// branchTransformerFile returns the file that contents, a branch Transformer,
// goes in, and what the file already holds. The Transformer is found by what
// it is, the apiVersion and kind contents has, in any hand-written YAML file of source: the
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

	generated, err := attributes.Read(ctx, source)
	if err != nil {
		return "", "", err
	}

	var files []string

	for _, r := range found {
		if generated.Generated(r.File) {
			continue
		}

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

// withDocument returns existing, a YAML stream, with document, the resource
// named name, added as its last document. It fails when existing already
// holds a resource of that name.
func withDocument(existing, name, document string) (string, error) {
	// Lenient: each document is a whole resource, of which this reads only the name.
	dec := yaml.NewDecoder(strings.NewReader(existing))

	for {
		var doc struct {
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
		}

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", fmt.Errorf("read the record: %w", err)
		}

		if doc.Metadata.Name == name {
			return "", fmt.Errorf("a Transformer of %s is already declared", name)
		}
	}

	return strings.TrimRight(existing, "\n") + "\n---\n" + document, nil
}
