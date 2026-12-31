// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// An UnguardedReport is the paths of a change that no check narrower than the
// whole tree reads, sorted.
type UnguardedReport struct {
	Paths []string
	// Unread, when set, is why the files from before the change can't tell which checks
	// it affects, so more are planned than read a path of it, and Paths says nothing.
	Unread string
}

// Unguarded returns the paths of change that no check of ws narrower than the
// whole tree is affected by, as Checks finds what affects each: neither among
// what it reads nor among the files it is built from. A check that reads every file
// affects every path, so it would make every path look guarded, and it is not
// counted.
func Unguarded(
	ctx context.Context, ws *core.Workspace, change *core.Changeset,
) (UnguardedReport, error) {
	l := &live{ws: ws}

	checks, err := l.checks(ctx)
	if err != nil {
		return UnguardedReport{}, err
	}

	planned, err := l.planned(ctx, change, checks)
	if err != nil {
		return UnguardedReport{}, err
	}

	changed, err := l.paths(ctx, change, model.AllFiles)
	if err != nil {
		return UnguardedReport{}, err
	}

	return unguardedReport(changed, planned, checks), nil
}

// unguardedReport returns the report of changed, the files of a change that affects
// planned, by checks, what each check declares it reads.
func unguardedReport(
	changed []string, planned []Planned, checks ownership.Declarations,
) UnguardedReport {
	for _, p := range planned {
		if p.Unread != "" {
			return UnguardedReport{Unread: p.Unread}
		}
	}

	return UnguardedReport{Paths: unguardedPaths(changed, planned, checks)}
}

// unguardedPaths returns those of changed, sorted, that no check of planned, the
// checks a change affects with the paths that affected each, is affected by but
// one that checks, what each declares it reads, says reads every file.
func unguardedPaths(changed []string, planned []Planned, checks ownership.Declarations) []string {
	guarded := map[string]bool{}

	for _, p := range planned {
		if wholeTree(checks[p.Name]) {
			continue
		}

		for _, path := range p.Reasons {
			guarded[path] = true
		}
	}

	out := slices.DeleteFunc(slices.Clone(changed), func(p string) bool { return guarded[p] })
	slices.Sort(out)

	return out
}

// wholeTree reports whether f reads every file of the workspace.
func wholeTree(f model.Files) bool {
	return slices.ContainsFunc(f.Inputs, func(p string) bool {
		return slices.Contains(model.AllFiles, p)
	})
}

// String returns r in Markdown, in the form Affected's String takes: a bold
// lead, then each path, or a line saying every path is read by a narrower
// check.
func (r UnguardedReport) String() string {
	var b strings.Builder

	b.WriteString("**Paths no narrower check reads:** ")

	if r.Unread != "" {
		fmt.Fprintf(&b, "not known. The files from before this change can't be read, so each "+
			"check they would decide is planned:\n\n```text\n%s\n```\n", r.Unread)

		return b.String()
	}

	if len(r.Paths) == 0 {
		b.WriteString("none; every path this change touches is read by a check narrower " +
			"than the whole tree.\n")

		return b.String()
	}

	fmt.Fprintf(&b, "%d, read by no check but those of the whole tree.\n\n", len(r.Paths))

	for _, p := range r.Paths {
		fmt.Fprintf(&b, "- `%s`\n", p)
	}

	return b.String()
}
