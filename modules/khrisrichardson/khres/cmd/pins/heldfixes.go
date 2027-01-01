// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/pins/floors"
	"dagger/pins/internal/dagger"
	"dagger/pins/updates"
)

// The rules of the check: a fix that the update policy keeps out, and a pin of a version
// that a vulnerability names.
const (
	heldFixRule      = "held-fix"
	namedVersionRule = "vulnerable-version"
)

// unfixedID names the notes of the vulnerabilities that no version fixes, one a package.
const unfixedID = "vulnerability-without-fix"

// unreadID names the note of the marked pins that no source of advisories reads.
const unreadID = "pins-without-advisories"

// unorderedID names the note of the versions that vulnerabilities name and nothing can order,
// and of the vulnerabilities that name none.
const unorderedID = "versions-without-order"

// askedOnID names the note of the day the advisories were written.
const askedOnID = "advisories-asked-on"

// heldFixesFiles is what HeldFixes reads: what Floors does, and the files with the marked
// pins that no source of advisories reads, which it counts.
var heldFixesFiles = declaration.Files{
	Inputs: slices.Concat(advisorySourceFiles,
		[]string{khrespins.MarkedFiles, updates.File, floors.File}),
}

// HeldFixes fails when update-policy.yaml keeps a pin from the fix of a known vulnerability.
//
// Floors leaves such a pin where it is, and a reconcile goes on. This names every one:
// the pin, its vulnerabilities, the version that fixes them and the rule, or the other
// pin that the fix would move past its own rule. Change the rule to take the fix, or
// leave it and the check fails on.
//
// It judges by the workspace's advisories.json, as Floors does, and reads no network. A
// note of its receipt says which day that file was written, however long ago.
// Without the file, or with a pin of a package that the file was not asked about, it could
// not run: write the file again with Advisories. A new advisory
// can make it fail with no change to the workspace, so one that lands changes behind its
// checks may skip this one there, and call it on a schedule.
//
// It fails too on a pin of a version that a vulnerability names by itself, with no fix, as
// the record of a malicious release does. Another version is free of it, and nothing says
// which one to take: choose it. Floors never moves a pin to such a version, so a fix that
// only such a release has fails here too, with the record as the reason.
//
// A pass does not mean that no pin has a known vulnerability. When no version is free of
// them all, floors takes the one with the fewest, and a note of the receipt names those that
// are left: no version fixes them, or the one that does has others. Nothing names a fix that
// a replace directive or Dagger's own Go SDK holds back. Vuln-validate finds what the code
// reaches of those.
//
// Another note names each version that a vulnerability names one by one and that the order of
// its ecosystem can't read. A pin is judged to be of it only when it is written the same.
//
// Its receipt examines each file with a pin it judged. A marked pin that no source of
// advisories reads, as an image's, is judged by nothing here. A note of the receipt says
// how many there are of each kind of package, and the check passes beside them. With no
// other pin it judged nothing, so it could not run.
// +check
func (*Pins) HeldFixes(ctx context.Context, ws *dagger.Workspace) error {
	source, err := directory.Resolved(ctx, ws, heldFixesFiles)
	if err != nil {
		return fmt.Errorf("find the pins: %w", err)
	}

	return heldFixes(ctx, treedirectory.Tree{Directory: source})
}

// heldFixes is HeldFixes of source.
func heldFixes(ctx context.Context, source tree.Tree) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("pins held-fixes", version)
	askedOn := ""

	var unfixed, unordered []string

	if err == nil {
		var floored *floors.Floored
		if floored, err = floors.Of(ctx, source); err == nil {
			judgeHeld(run, floored)

			err = errors.Join(floored.Unjudged(), noteUnread(ctx, run, source, floored.Judged))
			askedOn, unfixed = asked(floored.AskedOn), floored.Unfixed
			unordered = floored.Unread
		}
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	// After the reason that it could not run, which the outcome says in this order.
	for _, left := range unfixed {
		note(run, unfixedID, left)
	}

	if len(unordered) > 0 {
		note(run, unorderedID, "versions that nothing can order, each compared with a pin by its "+
			"text alone, and vulnerabilities that name no version, which judge no pin: "+
			strings.Join(unordered, ", "))
	}

	if askedOn != "" {
		note(run, askedOnID, askedOn)
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// noteUnread notes on run how many marked pins of source nothing judged. It is an error
// when no other was judged.
func noteUnread(ctx context.Context, run *sarif.Run, source tree.Tree, judged bool) error {
	left, err := floors.Unread(ctx, source)
	if err != nil {
		return err
	}

	said := left.String()

	switch {
	case said == "":
		return nil
	case !judged:
		return fmt.Errorf("nothing was judged: %s", said)
	}

	note(run, unreadID, said)

	return nil
}

// asked says when the advisories were written, given the day they state.
func asked(day string) string {
	if day == "" {
		return floors.File + " does not say when it was written"
	}

	return floors.File + " was written on " + day
}

// note adds the note id to run, which says text and leaves its outcome as it is.
func note(run *sarif.Run, id, text string) {
	run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
		WithDescriptor(sarif.NewReportingDescriptorReference().WithID(id)).
		WithMessage(sarif.NewTextMessage(text)))
}

// judgeHeld fills run with the files floored judged and what it holds in them.
func judgeHeld(run *sarif.Run, floored *floors.Floored) {
	found := make([]finding, len(floored.Held))
	for i, h := range floored.Held {
		found[i] = finding{uri: h.File, line: h.Line, rule: heldFixRule, message: h.Message}
		if h.Named {
			found[i].rule = namedVersionRule
		}
	}

	outcome.Reported(run, outcome.KindFile, floored.Files...)
	judge(run, found)
}
