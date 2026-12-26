// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	daggermodule "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/suppression"
)

// suppressionsProperty is the property of a run that holds how many comments of
// the module silence a linter.
const suppressionsProperty = "suppressions"

// Suppressions fails when a //nolint comment meant to be temporary is past its date.
//
// A temporary comment says so in its reason, by any of pending:, owner: and
// exp:, and must say all three, as in pending: #123 owner:name exp:2027-03-01.
// It fails after that date, in UTC, and when it lacks one of them. The check
// cannot tell that a reason with none of them is of a temporary one. As the date
// passes with no change to a file, the check runs again each day.
//
// golangci-lint's own nolintlint holds each comment to the linters it names, a
// reason and something to hide, but knows no date, and Lint, which would run it,
// runs again only when a file changes. So this is a check of its own, which runs
// no linter.
//
// Its receipt examines the module's Go files, those its packages have, and finds
// each fault at its line, and its suppressions property is how many //nolint
// comments they have. A file with one that does not parse could not run.
// +check
// +cache="24h"
func (m *GoModule) Suppressions(ctx context.Context) error {
	version, err := daggermodule.Version(ctx)
	run := outcome.NewRun("golangci-lint-validate suppressions", version)

	if err == nil {
		err = m.examineSuppressions(ctx, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// examineSuppressions fills run with the module's Go files and what is wrong
// with each temporary //nolint comment in them, and returns why it could not
// run, if it could not.
func (m *GoModule) examineSuppressions(ctx context.Context, run *sarif.Run) error {
	source := directory.Tree{Directory: m.Source}

	mods, err := source.Glob(ctx, module.GoMods)
	if err != nil {
		return fmt.Errorf("find the Go modules: %w", err)
	}

	files, err := source.Glob(ctx, module.GoSources)
	if err != nil {
		return fmt.Errorf("find the Go files: %w", err)
	}

	files = filesOf(m.Path, files, mods)
	if len(files) == 0 {
		return errors.New("the module has no Go file")
	}

	matches, err := source.Search(ctx, silencing, []string{module.GoSources})
	if err != nil {
		return fmt.Errorf("find the //nolint comments: %w", err)
	}

	run.Results = []*sarif.Result{}
	count, today := 0, time.Now()

	for _, file := range files {
		if !slices.ContainsFunc(matches, func(match tree.Match) bool { return match.File == file }) {
			continue
		}

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return err
		}

		comments, err := silenced(file, contents)
		if err != nil {
			return err
		}

		count += len(comments)
		run.Results = append(run.Results, overdue(file, comments, today)...)
	}

	outcome.Given(run, outcome.KindFile, files...)
	outcome.Property(run, suppressionsProperty, count)
	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// filesOf returns those of files that are of the packages of the module at dir,
// not of one nested in it or that it replaces, by mods, the go.mod files among
// theirs.
func filesOf(dir string, files, mods []string) []string {
	dirs := make(map[string]bool, len(mods))
	for _, mod := range mods {
		dirs[path.Dir(mod)] = true
	}

	return slices.DeleteFunc(slices.Clone(files), func(file string) bool {
		of, _ := module.Of(file, dirs)

		return of != dir
	})
}

// silencing matches what may be a comment that silences a linter, for a search:
// only a file with a match is parsed.
const silencing = `//[/ ]*nolint`

// silences matches the text of a comment that silences a linter, without the
// slashes and spaces it starts with, and what follows its nolint: the expression
// of pkg/result/processors/nolint_filter.go in golangci-lint.
var silences = regexp.MustCompile(`^nolint(?:$|[ :](.*))`)

// silence is a comment that silences a linter: its line, and the linters and the
// reason it gives.
type silence struct {
	line int
	text string
}

// silenced returns the comments of contents, the Go file at file, that silence a
// linter. One quoted in a string is no comment.
func silenced(file, contents string) ([]silence, error) {
	fset := token.NewFileSet()

	parsed, err := parser.ParseFile(fset, file, contents,
		parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("read the comments: %w", err)
	}

	var found []silence

	for _, group := range parsed.Comments {
		for _, comment := range group.List {
			text := strings.TrimLeft(comment.Text, "/ ")
			if said := silences.FindStringSubmatch(text); said != nil {
				found = append(found, silence{fset.PositionFor(comment.Slash, false).Line, said[1]})
			}
		}
	}

	return found, nil
}

// overdue returns a result for each of comments, those of file, that is of a
// temporary suppression with something wrong with it on today.
func overdue(file string, comments []silence, today time.Time) []*sarif.Result {
	var results []*sarif.Result

	for _, c := range comments {
		rule, message, faulty := suppression.Fault(c.text, today)
		if !faulty {
			continue
		}

		results = append(results, sarif.NewRuleResult(rule).
			WithMessage(sarif.NewTextMessage(message)).
			AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(file)).
				WithRegion(sarif.NewRegion().WithStartLine(c.line)))))
	}

	return results
}
