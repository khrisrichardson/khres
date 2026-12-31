// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Rules of the results the pinned checks find.
const (
	// ruleBinaryFixed is a binary reaching a vulnerability a tagged release
	// fixes.
	ruleBinaryFixed = "binary-reaches-fixed"
	// ruleBinaryUnaccepted is a binary reaching one no tagged release fixes,
	// which no statement accepts.
	ruleBinaryUnaccepted = "binary-reaches-unaccepted"
	// ruleLockFixed is a crate or npm tool locking dependencies with
	// vulnerabilities later versions fix.
	ruleLockFixed = "lock-has-fixed"
	// ruleLockRefused is a crate or npm tool locking a malicious release.
	ruleLockRefused = "lock-has-malicious"
	// rulePackageFixed is a Wolfi package with a vulnerability a later
	// version fixes.
	rulePackageFixed = "package-has-fixed"
	// ruleAcceptanceOutlives is a statement accepting what no finding has.
	ruleAcceptanceOutlives = "acceptance-outlives-finding"
	// ruleAcceptanceUnreasoned is a statement that gives no reason.
	ruleAcceptanceUnreasoned = "acceptance-gives-no-reason"
)

// A result is what a pinned check found by rule, at uri: a package URL, or a
// file of the workspace.
type result struct {
	uri, rule, message string
}

// receipt returns the error of run, the receipt of a check: fill fills it,
// unless err, why its tool's version could not be read, is set, and fill's
// error, or err, is why it could not run.
func receipt(
	ctx context.Context, run *sarif.Run, err error, fill func(run *sarif.Run) error,
) error {
	return notedReceipt(ctx, run, err, func(run *sarif.Run) ([]note, error) {
		return nil, fill(run)
	})
}

// askedOnID names the note of the day the advisories that a check judged by were written.
const askedOnID = "advisories-asked-on"

// note is what the receipt of a check says beside its verdict, under id.
type note struct{ id, text string }

// dated returns the note of when what a check judged by was written, or none for "".
func dated(written string) []note {
	if written == "" {
		return nil
	}

	return []note{{askedOnID, written}}
}

// notedReceipt is receipt for a check whose fill also returns what run is to note.
func notedReceipt(
	ctx context.Context, run *sarif.Run, err error, fill func(run *sarif.Run) ([]note, error),
) error {
	var notes []note

	if err == nil {
		notes, err = fill(run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	// After the reason that it could not run, which the outcome says in this order.
	for _, n := range notes {
		run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID(n.id)).
			WithMessage(sarif.NewTextMessage(n.text)))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// judgePinned fills run with found, what a check found, a result each, at its uri.
func judgePinned(run *sarif.Run, found []result) {
	run.Results = resultsOf(found)
	run.Invocations[0].WithExecutionSuccessful(true)
}

// resultsOf returns each of found as a result at its uri.
func resultsOf(found []result) []*sarif.Result {
	out := make([]*sarif.Result, 0, len(found))

	for _, r := range found {
		out = append(out, sarif.NewRuleResult(r.rule).
			WithMessage(sarif.NewTextMessage(r.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(r.uri)))}))
	}

	return out
}

// wolfiPURL returns the package URL of version of the Wolfi package name.
func wolfiPURL(name, version string) string {
	return "pkg:apk/wolfi/" + name + "@" + version
}

// cratePURL returns the package URL of a pinned crate's version.
func cratePURL(c pinnedCrate) string {
	return "pkg:cargo/" + c.name + "@" + c.version
}
