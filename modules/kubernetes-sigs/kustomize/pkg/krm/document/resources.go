// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package document

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/kio"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// A Resource is a document of a YAML file of a tree.
type Resource struct {
	// File is the path of the file that holds it.
	File string
	// Node is the document, as kyaml reads it.
	Node *kyaml.RNode
}

// Resources returns each document of the YAML files of source whose
// apiVersion and kind are those given, or of any apiVersion when apiVersion is
// empty, sorted by file and then in the order of its file. A document is found
// by what it is wherever source keeps it, and the files source's .krmignore
// leaves out are left out, as they are when a KRM function reads source.
func Resources(
	ctx context.Context, source tree.Tree, apiVersion, kind string,
) ([]Resource, error) {
	ignore, err := ignored(ctx, source)
	if err != nil {
		return nil, err
	}

	// A search narrows the files to read to those with a top-level line of the
	// kind; kyaml decides which of their documents are of it.
	matches, err := source.Search(ctx, kindLine(kind), declaration.YAMLFiles)
	if err != nil {
		return nil, err
	}

	var (
		out  []Resource
		last string
	)

	for _, m := range matches {
		if m.File == last || ignore.Ignored(m.File) {
			continue
		}

		last = m.File

		contents, err := source.Contents(ctx, m.File)
		if err != nil {
			return nil, err
		}

		nodes, err := Of(contents, apiVersion, kind)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.File, err)
		}

		for _, n := range nodes {
			out = append(out, Resource{File: m.File, Node: n})
		}
	}

	return out, nil
}

// Of returns the documents of contents, a YAML stream, whose apiVersion and
// kind are those given, or of any apiVersion when apiVersion is empty, in
// their order, as kyaml reads them.
func Of(contents, apiVersion, kind string) ([]*kyaml.RNode, error) {
	nodes, err := (&kio.ByteReader{
		Reader: strings.NewReader(contents), OmitReaderAnnotations: true,
	}).Read()
	if err != nil {
		return nil, fmt.Errorf("read the documents: %w", err)
	}

	var out []*kyaml.RNode

	for _, n := range nodes {
		if n.GetKind() == kind && (apiVersion == "" || n.GetApiVersion() == apiVersion) {
			out = append(out, n)
		}
	}

	return out, nil
}

// kindLine returns the pattern of a top-level kind line of kind, its value
// plain or quoted.
func kindLine(kind string) string {
	return `^kind:[ \t]*["']?` + regexp.QuoteMeta(kind) + `["']?[ \t]*$`
}

// ignored returns the .krmignore of source, which leaves nothing out when
// source has none.
func ignored(ctx context.Context, source tree.Tree) (*krmignore.Matcher, error) {
	exists, err := source.Exists(ctx, krmignore.File)
	if err != nil || !exists {
		return krmignore.New(""), err
	}

	contents, err := source.Contents(ctx, krmignore.File)
	if err != nil {
		return nil, err
	}

	return krmignore.New(contents), nil
}
