// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown/fenced"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/yaml/layout"

	"dagger/kustomize-transform/internal/dagger"
)

// markdowns matches the Markdown files whose YAML blocks Markdown lays out.
const markdowns = "**/*.md"

// yamlFiles is what Yaml reads, the YAML files and .gitattributes, which says
// which are generated, and lays out: the YAML files.
var yamlFiles = declaration.Files{
	Inputs: append([]string{declaration.Attributes}, declaration.YAMLFiles...),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.YAMLFiles, Part: declaration.Layout(),
	}},
}

// Yaml lays out every hand-written YAML file as kyaml writes it.
//
// It is the style of kubectl and kustomize: two spaces deep, with a sequence at
// its parent key's indentation. It keeps every comment and every key's order,
// and fails naming a file where it would change the data, or lose a comment.
// Its stale check fails when a file is not formatted.
// +generate
func (*KustomizeTransform) Yaml(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, yamlFiles, &cs, &err)

	source := yamlFiles.Source(ws)

	files, err := attributesdirectory.AuthoredYAML(ctx, source)
	if err != nil {
		return nil, err
	}

	if len(files) == 0 {
		return nil, foundNo(ctx, "yaml", "hand-written YAML file")
	}

	return laidOut(ctx, source, files, layout.Format)
}

// markdownFiles is what Markdown reads, the Markdown files and .gitattributes,
// which says which are generated, and lays out: the Markdown files.
var markdownFiles = declaration.Files{
	Inputs: []string{declaration.Attributes, markdowns},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{markdowns}, Part: declaration.Layout(),
	}},
}

// Markdown lays out the YAML blocks of every hand-written Markdown file.
//
// It writes each block as Yaml writes a file, and leaves the rest of the
// Markdown to the formatters of what it holds. Its stale check fails when a
// block is not formatted.
// +generate
func (*KustomizeTransform) Markdown(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, markdownFiles, &cs, &err)

	source := markdownFiles.Source(ws)

	files, err := attributesdirectory.Authored(ctx, source, markdowns)
	if err != nil {
		return nil, err
	}

	blocks := 0

	changed, err := laidOut(ctx, source, files, func(in string) (string, error) {
		out, n, formatErr := formatBlocks(in)
		blocks += n

		return out, formatErr
	})
	if err != nil {
		return nil, err
	}

	if blocks == 0 {
		return nil, foundNo(ctx, "markdown", "YAML block in a hand-written Markdown file")
	}

	return changed, nil
}

// laidOut returns what format changes of files, each a file of source. It fails
// naming every file format fails on.
func laidOut(
	ctx context.Context, source *dagger.Directory, files []string,
	format func(string) (string, error),
) (*dagger.Changeset, error) {
	var errs []error

	out := source

	for _, file := range files {
		in, err := source.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		got, err := format(in)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))

			continue
		}

		if got != in {
			out = out.WithNewFile(file, got)
		}
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return out.Changes(source), nil
}

// yamlBlock is a fenced YAML block in Markdown.
var yamlBlock = fenced.Block("yaml", "yml")

// formatBlocks returns in, a Markdown file, with each fenced YAML block laid
// out as a YAML file is, and how many there are. It fails naming the line of
// every block that is not.
func formatBlocks(in string) (out string, blocks int, err error) {
	out, err = fenced.Splice(in, yamlBlock, func(_ int, body string) (string, error) {
		blocks++

		got, formatErr := layout.Format(body)
		if formatErr != nil {
			return "", fmt.Errorf("the YAML block: %w", formatErr)
		}

		return got, nil
	})

	return out, blocks, err
}

// foundNo returns why the generator named name, which found no what, could not
// run: its search may be broken, and a stale check that passed would say that
// files nothing read are formatted.
func foundNo(ctx context.Context, name, what string) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("kustomize-transform "+name, version)
	outcome.Failed(run, errors.Join(err, fmt.Errorf("found no %s: mend the search, or, when the "+
		"workspace holds none, add %s to generate.skip of kustomize-transform in dagger.toml",
		what, name)))

	return outcome.Err(run)
}
