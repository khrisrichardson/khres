// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
)

// An UnguardedReport is the paths of a change that no check narrower than the
// whole tree reads, sorted.
type UnguardedReport struct {
	Paths []string
}

// Unguarded returns the paths of change that no check of ws narrower than the
// whole tree reaches, as Checks finds what reaches each: neither among what
// it reads nor among the files it is built from. A check that reads every file
// reaches every path, so it would make every path look guarded, and it is not
// counted. Neither is a check covered names, as uncovered says.
func Unguarded(
	ctx context.Context, ws *core.Workspace, change *core.Changeset, covered []string,
) (UnguardedReport, error) {
	l := &live{ws: ws}

	checks, err := l.checks(ctx, covered)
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

	return UnguardedReport{Paths: unguardedPaths(changed, planned, checks)}, nil
}

// unguardedPaths returns those of changed, sorted, that no check of planned, the
// checks a change reaches with the paths that woke each, reaches but one that
// checks, what each declares it reads, says reads every file.
func unguardedPaths(changed []string, planned []Planned, checks ownership.Declarations) []string {
	guarded := map[string]bool{}

	for _, p := range planned {
		if wholeTree(checks[p.Name]) {
			continue
		}

		for _, path := range p.Why {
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

// String returns r in Markdown, in the form Reached's String takes: a bold
// lead, then each path, or a line saying every path is read by a narrower
// check.
func (r UnguardedReport) String() string {
	var b strings.Builder

	b.WriteString("**Paths no narrower check reads:** ")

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
