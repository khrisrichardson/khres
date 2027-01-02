// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package documented finds the installs of a module that a Markdown file shows with no commit,
// for the module's DocumentedInstalls check, from any tree.
package documented

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// RuleUnpinned is the rule of an install that names no commit.
const RuleUnpinned = "install-without-commit"

// Inputs are the files Check reads: the Markdown files.
var Inputs = []string{"**/*.md"}

// search finds a line that may show an install, in the syntax every tree's Search reads.
const search = `dagger .*(install|\\$)|source *= *["']github[.]com/khrisrichardson/khres/`

var (
	// source is the module a dagger.toml installs from this repository.
	source = regexp.MustCompile(`source *= *["'](github\.com/khrisrichardson/khres/[^"']*)["']`)
	// install is what follows a dagger install, up to the end of inline code or of a command.
	// Flags of dagger's own, each with a value or none, may come before install.
	install = regexp.MustCompile("dagger(?:\\s+-[^\\s`;&|#]+(?:\\s+[^-\\s`;&|#][^\\s`;&|#]*)?)*" +
		"\\s+install\\s+([^`;&|#]*)")
	// pinned is the end of a module's address that names a commit, or a variable for one.
	pinned = regexp.MustCompile(`@([0-9a-f]{40}|\$\w+|\$\{\w+\})$`)
)

// Check is the check that each install shown names one.
var Check = &checks.Check{
	Name:  "validate documented-installs",
	Files: model.Files{Inputs: Inputs},
	Judge: func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		return Judge(ctx, place.Tree)
	},
}

// Judge returns the judgment of each Markdown file of in that shows an install: it finds each
// module of this repository that a dagger.toml installs, and each module of any repository
// that dagger install is given, with no commit. One in the workspace itself has none.
func Judge(ctx context.Context, in tree.Tree) (*checks.Judgment, error) {
	matches, err := in.Search(ctx, search, Inputs)
	if err != nil {
		return nil, fmt.Errorf("find what shows an install: %w", err)
	}

	files := make([]string, 0, len(matches))
	for _, match := range matches {
		files = append(files, match.File)
	}

	slices.Sort(files)

	judgment := &checks.Judgment{Kind: outcome.KindFile}

	for _, file := range slices.Compact(files) {
		contents, err := in.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		modules := installs(contents)
		if len(modules) > 0 {
			judgment.Examined = append(judgment.Examined, file)
		}

		for _, m := range modules {
			if !pinned.MatchString(m.address) {
				judgment.Found = append(judgment.Found, checks.Finding{
					URI: file, Rule: RuleUnpinned,
					Message: fmt.Sprintf("line %d installs %s at no commit, so whoever copies it "+
						"follows the main branch: end it in @ and a full commit, or a variable for one",
						m.line, m.address),
				})
			}
		}
	}

	return judgment, nil
}

// module is a module that is installed by its address, on a line counted from 1.
type module struct {
	line    int
	address string
}

// installs returns each module that the lines of contents, a Markdown file, install from
// another repository. A command's arguments may go on in the next line, after a backslash.
func installs(contents string) []module {
	var (
		modules []module
		command string
		began   int
	)

	lines := strings.Split(contents, "\n")
	for i, line := range lines {
		if command == "" {
			began = i + 1
		}

		command += line
		if rest, goesOn := strings.CutSuffix(command, "\\"); goesOn {
			command = rest + " "

			if i < len(lines)-1 {
				continue
			}
		}

		for _, m := range source.FindAllStringSubmatch(command, -1) {
			modules = append(modules, module{began, m[1]})
		}

		for _, m := range install.FindAllStringSubmatch(command, -1) {
			for word := range strings.FieldsSeq(m[1]) {
				if word = strings.TrimRight(strings.TrimLeft(word, quotes), quotes+".,:!?)"); isRemote(word) {
					modules = append(modules, module{began, word})
				}
			}
		}

		command = ""
	}

	return modules
}

// quotes are what a shell takes off a word.
const quotes = `"'`

// isRemote reports whether word, an argument of dagger install, is the address of a module in
// another repository: a path that starts with a host, which has a dot or a port, a scheme, or
// a variable that may hold one. Any other path is a directory of the workspace.
func isRemote(word string) bool {
	first, _, isPath := strings.Cut(word, "/")

	return isPath && !strings.HasPrefix(word, ".") && !strings.HasPrefix(word, "-") &&
		strings.ContainsAny(first, ".:$")
}
