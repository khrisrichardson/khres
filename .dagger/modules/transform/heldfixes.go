// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/transform/floors"
	"dagger/transform/internal/dagger"
	"dagger/transform/updates"
)

// heldFixRule is the rule of a fix that the update policy keeps out.
const heldFixRule = "held-fix"

// heldFixesFiles is what HeldFixes reads: what Floors reads, and changes nothing of.
var heldFixesFiles = declaration.Files{
	Inputs: slices.Concat(advisorySourceFiles, []string{updates.File, floors.File}),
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
// Its receipt examines each file whose pins it judged. A workspace with none has
// nothing to examine, so the check could not run there.
// +check
func (*Transform) HeldFixes(ctx context.Context, ws *dagger.Workspace) error {
	source := heldFixesFiles.Source(ws)

	return heldFixes(ctx, treedirectory.Tree{Directory: source})
}

// heldFixes is HeldFixes of source.
func heldFixes(ctx context.Context, source tree.Tree) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("transform held-fixes", version)

	if err == nil {
		var floored *floors.Floored
		if floored, err = floors.Of(ctx, source); err == nil {
			judgeHeld(run, floored)

			err = floored.Unjudged()
		}
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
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
