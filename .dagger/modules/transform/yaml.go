// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/kio"

	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"

	"dagger/transform/internal/dagger"
)

// yamlFormat formats every hand-written YAML file, and the YAML blocks of every
// hand-written Markdown file, in the workspace's YAML style: the one kyaml
// writes, as kubectl and kustomize do, two spaces deep, with a sequence at its
// parent key's indentation. kyaml formats in process, keeping every comment
// and every key's order. It writes a scalar on one line unless its value holds
// a line break, so a long value that should read across lines is a literal
// block, written with |. It fails when it finds no YAML file, or no YAML block.
func yamlFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	out := source
	// yamls and blocks count what it formats: the YAML files, and the YAML blocks.
	yamls, blocks := 0, 0

	for _, glob := range []string{"**/*.yaml", "**/*.yml", "**/*.md"} {
		files, err := attributesdirectory.Authored(ctx, source, glob)
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			in, err := source.File(file).Contents(ctx)
			if err != nil {
				return nil, err
			}

			format := formatYAML

			if strings.HasSuffix(file, ".md") {
				format = formatYAMLBlocks
				blocks += len(yamlBlock.FindAllStringIndex(in, -1))
			} else {
				yamls++
			}

			got, err := format(in)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}

			if got != in {
				out = out.WithNewFile(file, got)
			}
		}
	}

	if yamls == 0 {
		return nil, errNoFiles("hand-written YAML file")
	}

	if blocks == 0 {
		return nil, errNoFiles("YAML block in a hand-written Markdown file")
	}

	return out.Changes(source), nil
}

// formatYAML returns in, a YAML file of one or more documents, as kyaml writes
// it.
func formatYAML(in string) (string, error) {
	var out bytes.Buffer

	reader := &kio.ByteReader{Reader: strings.NewReader(in), OmitReaderAnnotations: true}
	err := kio.Pipeline{
		Inputs:  []kio.Reader{reader},
		Outputs: []kio.Writer{&kio.ByteWriter{Writer: &out}},
	}.Execute()

	return out.String(), err
}

// yamlBlock is a fenced YAML block in Markdown, without its fence's indent:
// its opening fence, its YAML, and its closing fence.
var yamlBlock = fencedBlock("yaml", "yml")

// formatYAMLBlocks returns in, a Markdown file, with each fenced YAML block
// formatted as formatYAML formats a file. It fails naming the line of every
// block that does not parse.
func formatYAMLBlocks(in string) (string, error) {
	return spliceBlocks(in, yamlBlock, func(_ int, body string) (string, error) {
		got, err := formatYAML(body)
		if err != nil {
			return "", fmt.Errorf("a YAML block that does not parse: %w", err)
		}

		return got, nil
	})
}
