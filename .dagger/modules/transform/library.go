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
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// libraryTable returns a Markdown table of the Go packages under dir's pkg
// directory, each linked from the README in dir, with the summary of its
// package doc: what each package does, as its own doc says, so a README
// cannot list a package it does not describe, nor miss one. A package of an
// internal or testdata directory is left out. A package with no package doc,
// or one that does not open with "Package <name> " and a verb, fails.
func (t *tables) libraryTable(ctx context.Context, dir string) (string, error) {
	files, err := t.source.Glob(ctx, path.Join(dir, libraryGlob))
	if err != nil {
		return "", fmt.Errorf("find the library of %s: %w", dir, err)
	}
	var pkgs []libraryPackage
	for _, pkg := range libraryDirs(files) {
		summary, err := t.packageSummary(ctx, pkg, files)
		if err != nil {
			return "", err
		}
		pkgs = append(pkgs, libraryPackage{dir: pkg, summary: summary})
	}
	if len(pkgs) == 0 {
		return "", fmt.Errorf("%s/pkg holds no Go package", dir)
	}
	return libraryRows(dir, pkgs)
}

// hasLibrary reports whether the project in dir has Go packages under pkg,
// but those of tests, of internal directories and of testdata.
func (t *tables) hasLibrary(ctx context.Context, dir string) (bool, error) {
	files, err := t.source.Glob(ctx, path.Join(dir, libraryGlob))
	if err != nil {
		return false, fmt.Errorf("find the library of %s: %w", dir, err)
	}
	return len(libraryDirs(files)) > 0, nil
}

// libraryGlob is the pattern of a project's library files, from its directory.
const libraryGlob = "pkg/**/*.go"

// A libraryPackage is a Go package of a project's library: its directory, from
// the workspace's root, and the summary of its package doc.
type libraryPackage struct {
	dir, summary string
}

// libraryDirs returns the directories of the Go packages files hold, sorted,
// but those of tests, of internal directories and of testdata.
func libraryDirs(files []string) []string {
	var dirs []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || slices.ContainsFunc(strings.Split(f, "/"),
			func(part string) bool { return part == "internal" || part == "testdata" }) {
			continue
		}
		dirs = append(dirs, path.Dir(f))
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

// packageSummary returns the summary of the package doc of the Go package in
// pkg, read from the one of files in it that holds the doc.
func (t *tables) packageSummary(ctx context.Context, pkg string, files []string) (string, error) {
	for _, f := range files {
		if path.Dir(f) != pkg || strings.HasSuffix(f, "_test.go") {
			continue
		}
		contents, err := t.source.File(f).Contents(ctx)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", f, err)
		}
		summary, ok, err := packageDoc(f, contents)
		if err != nil || ok {
			return summary, err
		}
	}
	return "", fmt.Errorf("the Go package in %s has no package doc", pkg)
}

// packageDoc returns the summary of the package doc the Go file named file,
// with contents, holds, without "Package <name> " and its final period,
// capitalized, and false when the file holds no package doc.
func packageDoc(file, contents string) (summary string, found bool, err error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, contents,
		parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return "", false, err
	}
	if f.Doc == nil {
		return "", false, nil
	}
	summary = firstSentence(strings.Join(strings.Fields(f.Doc.Text()), " "))
	opening := "Package " + f.Name.Name + " "
	what, ok := strings.CutPrefix(summary, opening)
	if !ok {
		return "", false, fmt.Errorf("the package doc of %s must open with %q, not %q",
			file, opening, summary)
	}
	if verb, _, _ := strings.Cut(what, " "); verb == "is" || verb == "are" {
		return "", false, fmt.Errorf("the package doc of %s must say what the package does, "+
			"with a verb such as reads or writes, not %q", file, summary)
	}
	r, size := utf8.DecodeRuneInString(what)
	return string(unicode.ToUpper(r)) + what[size:], true, nil
}

// libraryRows returns the table of pkgs, each linked from the README in dir.
func libraryRows(dir string, pkgs []libraryPackage) (string, error) {
	var b strings.Builder
	b.WriteString("| Package | What it does |\n| :--- | :--- |\n")
	for _, p := range pkgs {
		rel, err := filepath.Rel(dir, p.dir)
		if err != nil {
			return "", err
		}
		rel = filepath.ToSlash(rel)
		fmt.Fprintf(&b, "| [`%s`](%s) | %s |\n", rel, rel, cell(p.summary))
	}
	return b.String(), nil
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
