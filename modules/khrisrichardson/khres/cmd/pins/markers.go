// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/pins/internal/dagger"
)

// unreadMarkerRule is the rule of the check: a marker that no lookup reads.
const unreadMarkerRule = "unread-marker"

// markersFiles is what Markers reads: each file that holds a marker, of a kind that is read
// or not.
var markersFiles = declaration.Files{
	Inputs: []string{khrespins.MarkedFiles, khrespins.UnreadFiles},
}

// Markers fails when a pin's marker cannot be read.
//
// A pin that nothing reads goes stale unseen: it is in no lookup, and no advisory is matched
// to it. So a marker that is malformed, or that stands beside no value of its own, is
// found, and so is one in a file of a kind that no pin is read in, such as a script with no
// ending. A document that shows a marker, in Markdown or as plain text, is left out, and so
// are Go's tests and what the .krmignore lists.
//
// Its receipt examines each file that holds a marker, and finds each that cannot be read. A
// workspace with no marker has nothing to examine, so the check could not run there.
// +check
func (*Pins) Markers(ctx context.Context, ws *dagger.Workspace) error {
	source, err := directory.Resolved(ctx, ws, markersFiles)
	if err != nil {
		return fmt.Errorf("find the markers: %w", err)
	}

	return markers(ctx, treedirectory.Tree{Directory: source})
}

// markers is Markers of source.
func markers(ctx context.Context, source tree.Tree) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("pins markers", version)

	if err == nil {
		var (
			examined []string
			wrong    []khrespins.Mismark
		)

		if examined, wrong, err = khrespins.Misread(ctx, source); err == nil {
			found := make([]finding, 0, len(wrong))
			for _, w := range wrong {
				found = append(found, finding{uri: w.File, rule: unreadMarkerRule, message: w.Message})
			}

			outcome.Reported(run, outcome.KindFile, examined...)
			judge(run, found)
		}
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}
