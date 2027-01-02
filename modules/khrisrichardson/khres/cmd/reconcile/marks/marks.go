// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package marks judges whether a generator writes each file that a workspace marks
// generated, for the module's Marks check, from any tree. Which generators there are, its
// caller says.
package marks

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Files is what the check reads: every file, since a .gitattributes may mark any, and the
// modules, whose generators Dagger finds.
var Files = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "reconcile marks",
	Files: model.Files(Files),
	Needs: "Dagger's list of the workspace's generators",
}

// writtenBy starts the comment above a mark that says what writes the files it marks when no
// generator declares it, and why: "# written by buf: the API's stubs".
const writtenBy = "written by "

const (
	// staleCheck ends the path of the check Dagger adds for each generator.
	staleCheck = "/stale"
	// actionUp is the action whose skip says nothing of what a generator writes.
	actionUp = "up"
)

// A Note is what the check says of the marks that it accepted.
type Note struct{ ID, Text string }

// Judge returns the judgment of the files of source: it examines each, and finds each that a
// .gitattributes marks generated, that none of generators, by name, declares it writes
// whole, and whose mark no comment says what writes it. It notes each mark that has such a
// comment, and each file marked whose generators skipped, the functions that the workspace
// skips, or the network keep every change from being judged by. It notes undeclared too, the
// generators that declare nothing: what those write counts as written by none, which can only
// add a finding. Its error is why it could not read a mark or a claim.
func Judge(
	ctx context.Context, source tree.Tree, generators ownership.Declarations,
	undeclared []string, skipped []skip.Function,
) (*checks.Judgment, []Note, error) {
	rules, err := attributes.Read(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	files, err := source.Matching(ctx, []string{"**"})
	if err != nil {
		return nil, nil, err
	}

	judged, unjudged := split(generators, skipped)

	written, err := judged.Whole(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	unheld, err := unjudged.Whole(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	judgment := &checks.Judgment{Kind: outcome.KindFile, Examined: files}

	var alone []string

	elsewhere := map[string]int{}

	for _, file := range files {
		marker := rules.Marker(file)
		if marker == nil || holds(written, file) {
			continue
		}

		if holds(unheld, file) {
			alone = append(alone, file)

			continue
		}

		if by := says(marker.Comment); by != "" {
			elsewhere[marker.Pattern+", "+by]++

			continue
		}

		judgment.Found = append(judgment.Found, checks.Finding{
			URI: file, Rule: "marked-by-hand",
			Message: "is marked generated in a .gitattributes, so the checks of hand-written files " +
				"leave it out, and no generator declares that it writes all of it, so no check " +
				"judges it: remove the mark, declare the file in the generator that writes it, or " +
				"say above the mark what else does, as # " + writtenBy + "<tool or generator>: <reason>",
		})
	}

	return judgment, notes(undeclared, alone, elsewhere), nil
}

// holds reports whether sorted, in order, has file.
func holds(sorted []string, file string) bool {
	_, ok := slices.BinarySearch(sorted, file)

	return ok
}

// says returns the line of comment, the text above a mark, that says what writes the files it
// marks and why, or "".
func says(comment string) string {
	for line := range strings.SplitSeq(comment, "\n") {
		if by, ok := strings.CutPrefix(line, writtenBy); ok {
			tool, reason, _ := strings.Cut(by, ":")
			if strings.TrimSpace(tool) != "" && strings.TrimSpace(reason) != "" {
				return line
			}
		}
	}

	return ""
}

// split returns those of generators whose stale check judges a change, and those that it
// doesn't: one that follows the network, which no change wakes, and one that skipped names, or
// whose stale check it does.
func split(
	generators ownership.Declarations, skipped []skip.Function,
) (judged, unjudged ownership.Declarations) {
	// A skip names a function as GraphQL does, serverVersions, and Dagger lists it as the CLI
	// does, server-versions.
	plain := func(name string) string { return strings.ToLower(strings.ReplaceAll(name, "-", "")) }

	off := map[string]bool{}

	for _, f := range skipped {
		if f.Action != actionUp {
			off[plain(f.Module+"/"+strings.TrimSuffix(f.Name, staleCheck))] = true
		}
	}

	judged, unjudged = ownership.Declarations{}, ownership.Declarations{}

	for name, files := range generators {
		if files.Network && !files.OnChange || off[plain(name)] {
			unjudged[name] = files
		} else {
			judged[name] = files
		}
	}

	return judged, unjudged
}

// notes returns the notes of undeclared, the generators that declare nothing, of alone, the
// files that only a generator writes that no change is judged by, and of elsewhere, how many
// files each mark with a comment marks.
func notes(undeclared, alone []string, elsewhere map[string]int) []Note {
	var out []Note

	if len(undeclared) > 0 {
		out = append(out, Note{ID: "undeclared-generators", Text: "these generators declare " +
			"nothing they write, so what they write counts as written by none: " +
			strings.Join(undeclared, ", ")})
	}

	if len(alone) > 0 {
		out = append(out, Note{ID: "no-stale-check", Text: "no check of a change judges these " +
			"files, whose generators follow the network or are skipped: " + strings.Join(alone, ", ")})
	}

	for _, mark := range slices.Sorted(maps.Keys(elsewhere)) {
		out = append(out, Note{ID: "written-elsewhere", Text: fmt.Sprintf(
			"no check judges the files that this marks, %d of them: %s", elsewhere[mark], mark)})
	}

	return out
}
