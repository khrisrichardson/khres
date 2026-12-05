// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"
)

// libraryFunc is an exported function of a Go library: its call, as its
// parameters name it, its file and line, and the first sentence of its doc
// comment, without its name.
type libraryFunc struct {
	name, call, file string
	line             int
	summary          string
}

// libraryTable returns a Markdown table of the exported functions of the Go
// packages under dir's pkg directory, each linked from the README in dir, with
// the first sentence of its doc comment. A function with no doc comment that
// begins with its name fails, so the table cannot list one it cannot describe.
func (t *tables) libraryTable(ctx context.Context, dir string) (string, error) {
	files, err := t.source.Glob(ctx, path.Join(dir, "pkg/*/*.go"))
	if err != nil {
		return "", fmt.Errorf("find the library of %s: %w", dir, err)
	}
	var funcs []libraryFunc
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		contents, err := t.source.File(file).Contents(ctx)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file, err)
		}
		found, err := libraryFuncs(file, contents)
		if err != nil {
			return "", err
		}
		funcs = append(funcs, found...)
	}
	if len(funcs) == 0 {
		return "", fmt.Errorf("%s/pkg holds no exported function", dir)
	}
	slices.SortFunc(funcs, func(a, b libraryFunc) int {
		return strings.Compare(a.file+"\x00"+a.name, b.file+"\x00"+b.name)
	})
	var b strings.Builder
	b.WriteString("| Function | What it does |\n| :--- | :--- |\n")
	for _, f := range funcs {
		link, err := linkTo(dir, "`"+f.call+"`", f.file, f.line)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "| %s | %s |\n", link, cell(f.summary))
	}
	return b.String(), nil
}

// libraryFuncs returns the exported top-level functions a Go file declares.
func libraryFuncs(file, contents string) ([]libraryFunc, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, contents, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var out []libraryFunc
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !fn.Name.IsExported() {
			continue
		}
		name := fn.Name.Name
		comment := strings.Join(strings.Fields(fn.Doc.Text()), " ")
		rest, ok := strings.CutPrefix(comment, name+" ")
		if !ok {
			return nil, fmt.Errorf("%s: the doc comment of %s does not begin with its name", file, name)
		}
		var params []string
		for _, field := range fn.Type.Params.List {
			for _, n := range field.Names {
				params = append(params, n.Name)
			}
		}
		out = append(out, libraryFunc{
			name:    name,
			call:    name + "(" + strings.Join(params, ", ") + ")",
			file:    file,
			line:    fset.Position(fn.Pos()).Line,
			summary: firstSentence(strings.ToUpper(rest[:1]) + rest[1:]),
		})
	}
	return out, nil
}

// firstSentence returns text up to the end of its first sentence, without its
// period: a period followed by a space, or by nothing, as go/doc's Synopsis
// reads one, but not the period of an abbreviation, such as e.g., which ends
// no sentence. A period inside a word, as in a file name, ends none either.
// Every summary in the docs tables is taken this way.
func firstSentence(text string) string {
	for i := range len(text) {
		if text[i] != '.' {
			continue
		}
		if i+1 == len(text) {
			return text[:i]
		}
		if text[i+1] == ' ' && !abbreviation(text[:i+1]) {
			return text[:i]
		}
	}
	return strings.TrimSuffix(text, ".")
}

// abbreviations end with a period that ends no sentence.
var abbreviations = []string{"e.g.", "i.e.", "cf.", "vs.", "etc."}

// abbreviation reports whether text ends with an abbreviation, as a word.
func abbreviation(text string) bool {
	word := text[strings.LastIndexAny(text, " (")+1:]
	return slices.Contains(abbreviations, strings.ToLower(word))
}
