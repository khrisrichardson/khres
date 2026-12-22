// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// libraryTable returns a Markdown table of the Go packages of the library of the
// project in dir, each linked from the README in dir, with the summary of its
// package doc: what each package does, as its own doc says, so a README
// cannot list a package it does not describe, nor miss one, and whether it is
// plain Go, depending on none of Dagger's code. Below the table,
// each package doc that says more than its summary is folded whole in a
// <details> element, as go doc shows it, so the README explains a package only
// in its own words.
// libraryDirs says which packages those are. A package with
// no package doc, or one that does not open with "Package <name> " and a verb,
// fails.
func (t *tables) libraryTable(ctx context.Context, dir string) (string, error) {
	files, err := t.source.Glob(ctx, path.Join(dir, libraryGlob))
	if err != nil {
		return "", fmt.Errorf("find the library of %s: %w", dir, err)
	}

	var pkgs []libraryPackage

	for _, pkg := range libraryDirs(dir, files) {
		p, err := t.packageSummary(ctx, pkg, files)
		if err != nil {
			return "", err
		}

		if p.plainGo, err = t.plainGo(ctx, pkg); err != nil {
			return "", err
		}

		pkgs = append(pkgs, p)
	}

	if len(pkgs) == 0 {
		return "", fmt.Errorf("%s holds no Go package of a library", dir)
	}

	return libraryRows(dir, pkgs)
}

// hasLibrary reports whether the project in dir has Go packages of a library.
func (t *tables) hasLibrary(ctx context.Context, dir string) (bool, error) {
	files, err := t.source.Glob(ctx, path.Join(dir, libraryGlob))
	if err != nil {
		return false, fmt.Errorf("find the library of %s: %w", dir, err)
	}

	return len(libraryDirs(dir, files)) > 0, nil
}

// libraryGlob is the pattern of a project's Go files, from its directory, among
// which libraryDirs finds its library's.
const libraryGlob = "**/*.go"

// A libraryPackage is a Go package of a project's library: its directory, from
// the workspace's root, the summary of its package doc, the whole doc, in
// Markdown, empty when the summary is all of it, and whether it depends on
// none of Dagger's code.
type libraryPackage struct {
	dir, summary, body string
	plainGo            bool
}

// libraryDirs returns the directories of the Go packages of the library of the
// project in dir, sorted, found among files: every package but its commands, in
// cmd, its KRM function's types, in api, and those of tests, of internal
// directories and of testdata. A project keeps its library where it likes, in
// pkg or in a Go module of its own.
func libraryDirs(dir string, files []string) []string {
	var dirs []string

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || slices.ContainsFunc(strings.Split(f, "/"),
			func(part string) bool { return part == "internal" || part == "testdata" }) {
			continue
		}

		top, _, _ := strings.Cut(strings.TrimPrefix(f, dir+"/"), "/")
		if top == "cmd" || top == "api" {
			continue
		}

		dirs = append(dirs, path.Dir(f))
	}

	slices.Sort(dirs)

	return slices.Compact(dirs)
}

// packageSummary returns the Go package in pkg with its package doc, read from
// the one of files in it that holds the doc.
func (t *tables) packageSummary(
	ctx context.Context, pkg string, files []string,
) (libraryPackage, error) {
	for _, f := range files {
		if path.Dir(f) != pkg || strings.HasSuffix(f, "_test.go") {
			continue
		}

		contents, err := t.source.File(f).Contents(ctx)
		if err != nil {
			return libraryPackage{}, fmt.Errorf("read %s: %w", f, err)
		}

		summary, body, ok, err := packageDoc(f, contents)
		if err != nil || ok {
			return libraryPackage{dir: pkg, summary: summary, body: body}, err
		}
	}

	return libraryPackage{}, fmt.Errorf("the Go package in %s has no package doc", pkg)
}

// packageDoc returns the summary of the package doc the Go file named file,
// with contents, holds, without "Package <name> " and its final period,
// capitalized; the whole doc, rendered in Markdown as go/doc/comment renders
// it, empty when the summary is all of it; and false when the file holds no
// package doc.
func packageDoc(file, contents string) (summary, body string, found bool, err error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, contents,
		parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return "", "", false, err
	}

	if f.Doc == nil {
		return "", "", false, nil
	}

	text := f.Doc.Text()
	summary = firstSentence(strings.Join(strings.Fields(text), " "))
	opening := "Package " + f.Name.Name + " "

	what, ok := strings.CutPrefix(summary, opening)
	if !ok {
		return "", "", false, fmt.Errorf("the package doc of %s must open with %q, not %q",
			file, opening, summary)
	}

	if verb, _, _ := strings.Cut(what, " "); verb == "is" || verb == "are" {
		return "", "", false, fmt.Errorf("the package doc of %s must say what the package does, "+
			"with a verb such as reads or writes, not %q", file, summary)
	}

	r, size := utf8.DecodeRuneInString(what)

	return string(unicode.ToUpper(r)) + what[size:], docBody(text), true, nil
}

// docBody returns a doc comment's text in Markdown, as go/doc/comment renders
// it: paragraphs, lists and code blocks as the comment writes them, but each
// code block fenced, as markdownlint holds a README's code blocks to be. A doc
// link, which names a symbol only go doc resolves, stays as written. It is
// empty when the first sentence is all of the text, which the summary already
// says.
func docBody(text string) string {
	if strings.TrimSpace(text[sentenceEnd(strings.ReplaceAll(text, "\n", " ")):]) == "" {
		return ""
	}

	var p comment.Parser

	doc := p.Parse(text)
	printer := comment.Printer{DocLinkURL: func(*comment.DocLink) string { return "" }}

	var b strings.Builder

	for i, block := range doc.Content {
		if i > 0 {
			b.WriteString("\n")
		}

		if code, ok := block.(*comment.Code); ok {
			b.WriteString("```text\n" + code.Text + "```\n")

			continue
		}

		b.Write(printer.Markdown(&comment.Doc{Content: []comment.Block{block}, Links: doc.Links}))
	}

	return b.String()
}

// libraryRows returns the table of pkgs, each linked from the README in dir,
// and, below it, each package doc that says more than its summary, folded
// under the package's path.
func libraryRows(dir string, pkgs []libraryPackage) (string, error) {
	var b, bodies strings.Builder
	b.WriteString("| Package | What it does | Plain Go |\n| :--- | :--- | :--- |\n")

	for _, p := range pkgs {
		rel, err := filepath.Rel(dir, p.dir)
		if err != nil {
			return "", err
		}

		rel = filepath.ToSlash(rel)

		plain := "no"
		if p.plainGo {
			plain = "yes"
		}

		fmt.Fprintf(&b, "| [`%s`](%s) | %s | %s |\n", rel, rel, cell(p.summary), plain)

		if p.body != "" {
			bodies.WriteString("\n" + collapse(p.body, rel))
		}
	}

	return b.String() + bodies.String(), nil
}

// firstSentence returns text up to the end of its first sentence, without its
// period: a period followed by a space, or by nothing, as go/doc's Synopsis
// reads one, but not the period of an abbreviation, such as e.g., which ends
// no sentence. A period inside a word, as in a file name, ends none either.
// Every summary in the docs tables is taken this way.
func firstSentence(text string) string {
	end := sentenceEnd(text)
	if end < len(text) || strings.HasSuffix(text, ".") {
		return text[:end-1]
	}

	return text
}

// sentenceEnd returns the index just past the period that ends text's first
// sentence, as firstSentence finds it, or len(text) when no period ends one.
func sentenceEnd(text string) int {
	for i := range len(text) {
		if text[i] != '.' {
			continue
		}

		if i+1 == len(text) || text[i+1] == ' ' && !abbreviation(text[:i+1]) {
			return i + 1
		}
	}

	return len(text)
}

// abbreviations end with a period that ends no sentence.
var abbreviations = []string{"e.g.", "i.e.", "cf.", "vs.", "etc."}

// abbreviation reports whether text ends with an abbreviation, as a word.
func abbreviation(text string) bool {
	word := text[strings.LastIndexAny(text, " (")+1:]

	return slices.Contains(abbreviations, strings.ToLower(word))
}
