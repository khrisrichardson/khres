// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"dagger/transform/internal/dagger/clients/kustomize"

	"github.com/khrisrichardson/khres/pkg/project"
)

// pinsDoc matches what a pin transformer's API package says it pins, in its
// package comment, such as "Package v1alpha1 defines the ... Transformer API,
// which pins Git tags".
var pinsDoc = regexp.MustCompile(`Transformer API, which pins ([^.]+)\.`)

// verifiesDoc matches what a pin transformer's API package says verifies each
// pin it writes, such as "Each pin is verified by the commit it names, ...".
var verifiesDoc = regexp.MustCompile(`Each pin is verified by ([^.]+)\.`)

// pinTransformer is a KRM function as the docs show it, and for a pin
// transformer, what it pins and how each pin is verified.
type pinTransformer struct {
	// name is its project's name, such as git/git, as the docs show it.
	name string
	// module is its Go module's path, by which the kustomize module names it.
	module string
	// root is its Go module's directory, such as modules/git/git.
	root string
	// main is the directory of its KRM function's main package.
	main string
	// api is its Transformer API package's directory, empty for a function
	// that serves none.
	api string
	// after are the names, as the docs show them, of the pin transformers it
	// runs after; for a function that is no pin transformer, the module paths
	// of the functions it runs after.
	after []string
	// pins is what it pins, such as Git tags, as its API package says.
	pins string
	// verifies is what verifies each pin it writes, as its API package says.
	verifies string
	// claims are the setters of the workspace it pins.
	claims []string
	// fn is the function itself.
	fn *kustomize.KustomizeKrmFunction
}

// krmFunctions returns every KRM function the kustomize module finds, in the
// order they run, with what the docs show of each but what it pins, read
// once.
func (t *tables) krmFunctions(ctx context.Context) ([]pinTransformer, error) {
	return t.functions.get(func() ([]pinTransformer, error) { return t.readKrmFunctions(ctx) })
}

// readKrmFunctions reads what krmFunctions returns.
func (t *tables) readKrmFunctions(ctx context.Context) ([]pinTransformer, error) {
	found, err := kustomize.New().Functions(ctx, t.source)
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	out := make([]pinTransformer, len(found))

	for i := range found {
		if out[i], err = docFunction(ctx, &found[i]); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// docFunction returns what the docs show of fn but what it pins.
func docFunction(ctx context.Context, fn *kustomize.KustomizeKrmFunction) (pinTransformer, error) {
	f := pinTransformer{fn: fn}

	var err error
	if f.module, err = fn.Name(ctx); err != nil {
		return f, err
	}

	if f.root, err = fn.Root(ctx); err != nil {
		return f, err
	}

	if f.main, err = fn.Main(ctx); err != nil {
		return f, err
	}

	var ok bool
	if f.name, ok = project.Of(f.root); !ok {
		return f, fmt.Errorf("%s is in no project", f.root)
	}

	if f.api, err = fn.API(ctx); err != nil {
		return f, err
	}

	f.after, err = fn.After(ctx)

	return f, err
}

// pinTransformers returns the pin transformers: the KRM functions the
// kustomize module finds that pin a setter of the workspace, as their Claims
// say, in the order transform/pins runs them, read once.
func (t *tables) pinTransformers(ctx context.Context) ([]pinTransformer, error) {
	return t.transformers.get(func() ([]pinTransformer, error) { return t.readPinTransformers(ctx) })
}

// readPinTransformers reads what pinTransformers returns.
func (t *tables) readPinTransformers(ctx context.Context) ([]pinTransformer, error) {
	functions, err := t.krmFunctions(ctx)
	if err != nil {
		return nil, err
	}

	pins, err := t.workspacePins(ctx)
	if err != nil {
		return nil, err
	}

	fns := make([]*kustomize.KustomizeKrmFunction, len(functions))
	for i := range functions {
		fns[i] = functions[i].fn
	}

	claims, err := claimsOf(ctx, fns, claimable(pins))
	if err != nil {
		return nil, err
	}

	moving := movesPins(claims)
	out := make([]pinTransformer, len(moving))
	names := map[string]string{}

	for k, i := range moving {
		f := &out[k]

		*f = functions[i]
		f.claims = claims[i]

		if f.api == "" {
			return nil, fmt.Errorf("%s pins setters but serves no Transformer API "+
				"to configure it", f.module)
		}

		if f.pins, f.verifies, err = t.apiDoc(ctx, f.api); err != nil {
			return nil, err
		}

		names[f.module] = f.name
	}
	// The kustomize module names each function it runs after by its module's
	// path; the docs show its project's name, of those that pin.
	for i := range out {
		var after []string

		for _, module := range out[i].after {
			if name, ok := names[module]; ok {
				after = append(after, name)
			}
		}

		out[i].after = after
	}

	return out, nil
}

// apiDoc returns what the pin transformer whose Transformer API is in dir
// pins, and what verifies each pin it writes, as the API package's comment
// says.
func (t *tables) apiDoc(ctx context.Context, dir string) (pins, verifies string, err error) {
	files, err := t.source.Directory(dir).Glob(ctx, "*.go")
	if err != nil {
		return "", "", err
	}

	fset := token.NewFileSet()

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}

		file := path.Join(dir, f)

		contents, err := t.source.File(file).Contents(ctx)
		if err != nil {
			return "", "", err
		}

		mode := parser.PackageClauseOnly | parser.ParseComments

		parsed, err := parser.ParseFile(fset, file, contents, mode)
		if err != nil {
			return "", "", fmt.Errorf("parse %s: %w", file, err)
		}

		if parsed.Doc == nil {
			continue
		}

		doc := strings.Join(strings.Fields(parsed.Doc.Text()), " ")

		p, v := pinsDoc.FindStringSubmatch(doc), verifiesDoc.FindStringSubmatch(doc)
		switch {
		case p == nil:
			continue
		case v == nil:
			return "", "", fmt.Errorf("the package comment of %s says nothing that verifies "+
				"its pins, as \"Each pin is verified by ...\"", dir)
		}

		return p[1], v[1], nil
	}

	return "", "", fmt.Errorf("the package comment of %s says nothing it pins, "+
		"as \"Transformer API, which pins ...\"", dir)
}

// transformersList returns a Markdown list of the pin transformers, each linked
// from a README in dir to its project, with what it pins.
func (t *tables) transformersList(ctx context.Context, dir string) (string, error) {
	transformers, err := t.pinTransformers(ctx)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	for i := range transformers {
		f := &transformers[i]

		rel, err := filepath.Rel(dir, f.root)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "- [`%s`](%s): %s\n", f.name, filepath.ToSlash(rel), f.pins)
	}

	return b.String(), nil
}

// orderGraph returns a Mermaid flowchart of the order transform/pins runs the
// pin transformers in: from the workspace to each that runs after no other,
// from each to those that run after it, and from each that none runs after to
// the one diff dagger generate applies.
func (t *tables) orderGraph(ctx context.Context) (string, error) {
	transformers, err := t.pinTransformers(ctx)
	if err != nil {
		return "", err
	}

	return order(transformers), nil
}

// order returns the Mermaid flowchart orderGraph draws for transformers.
func order(transformers []pinTransformer) string {
	var (
		first, edges, last strings.Builder
		nodes              strings.Builder
	)

	for i := range transformers {
		f := &transformers[i]
		fmt.Fprintf(&nodes, "        %s[\"%s<br/>%s\"]\n", node(f.name), f.name, f.pins)

		if len(f.after) == 0 {
			fmt.Fprintf(&first, "    ws --> %s\n", node(f.name))
		}

		for _, a := range f.after {
			fmt.Fprintf(&edges, "        %s --> %s\n", node(a), node(f.name))
		}

		if !slices.ContainsFunc(transformers, func(o pinTransformer) bool {
			return slices.Contains(o.after, f.name)
		}) {
			fmt.Fprintf(&last, "    %s --> cs\n", node(f.name))
		}
	}

	return "```mermaid\nflowchart LR\n" +
		"    ws[(\"workspace\")]\n" +
		first.String() +
		"    subgraph pins[\"the pin transformers, in order\"]\n" +
		"        direction LR\n" +
		nodes.String() + edges.String() +
		"    end\n" +
		last.String() +
		"    cs[\"one diff\"] -->|dagger generate| ws\n" +
		"```\n"
}
