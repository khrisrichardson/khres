// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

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

// heldFixRule is the rule of a fix that the update policy keeps out.
const heldFixRule = "held-fix"

// unreadID names the note of the marked pins that no source of advisories reads.
const unreadID = "pins-without-advisories"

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
// It judges by the workspace's advisories.json, as Floors does, and reads no network.
// Without the file, or with a pin of a package that the file was not asked about, it could
// not run: write the file again with Advisories. A new advisory
// can make it fail with no change to the workspace, so one that lands changes behind its
// checks may skip this one there, and call it on a schedule.
//
// A pass does not mean that no pin has a known vulnerability. It does not name a fix
// that a replace directive or Dagger's own Go SDK holds back, nor a vulnerability that
// no version fixes. Vuln-validate finds what the code reaches of those.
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

	if err == nil {
		var floored *floors.Floored
		if floored, err = floors.Of(ctx, source); err == nil {
			judgeHeld(run, floored)

			err = errors.Join(floored.Unjudged(), noteUnread(ctx, run, source))
		}
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// noteUnread notes on run how many marked pins of source nothing judged. It is an error
// when run judged no other.
func noteUnread(ctx context.Context, run *sarif.Run, source tree.Tree) error {
	left, err := floors.Unread(ctx, source)
	if err != nil {
		return err
	}

	said := left.String()

	switch {
	case said == "":
		return nil
	case len(run.Artifacts) == 0:
		return fmt.Errorf("nothing was judged: %s", said)
	}

	run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
		WithDescriptor(sarif.NewReportingDescriptorReference().WithID(unreadID)).
		WithMessage(sarif.NewTextMessage(said)))

	return nil
}

// judgeHeld fills run with the files floored judged and each fix held in them.
func judgeHeld(run *sarif.Run, floored *floors.Floored) {
	found := make([]finding, len(floored.Held))
	for i, h := range floored.Held {
		found[i] = finding{uri: h.File, line: h.Line, rule: heldFixRule, message: h.Message}
	}

	outcome.Reported(run, outcome.KindFile, floored.Files...)
	judge(run, found)
}
