// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/pins/floors"
	"dagger/pins/internal/dagger"
	"dagger/pins/updates"
)

// editedAdvisoriesRule is the rule of the check: what the advisories say that no source did.
const editedAdvisoriesRule = "advisories-edited"

// changedSinceID names the notes of what the advisories lack that may be new since.
const changedSinceID = "advisories-changed-since"

// otherRegistriesID names the note of the registries asked in place of the public ones.
const otherRegistriesID = "other-registries"

// maxDifferences is how many differences the check names one by one. A file that another
// release of the generator wrote may differ in every record.
const maxDifferences = 20

// advisoriesEditedFiles is what AdvisoriesEdited reads: what Advisories does, and what that
// writes.
var advisoriesEditedFiles = declaration.Files{
	Inputs: slices.Concat(
		advisorySourceFiles, advisorySourceLocks, []string{updates.File, floors.File}),
	Network: true,
}

// AdvisoriesEdited fails when advisories.json says what no source of advisories did.
//
// HeldFixes, Floors and the checks of vuln-validate take that file at its word. A record that
// someone deletes from it, or whose fix they change, would hide a vulnerability from each, in
// a generated file that a reviewer is not shown. So this asks each source again about every
// package that the workspace pins and locks, and compares.
//
// What a source has changed since the day the file names is no edit, so a note of the receipt
// names each instead, and Advisories writes it. Such a change is excused for 14 days, as
// AdvisoriesAge has it, and fails in an older file: the day is the file's own word. Osv.dev
// dates its records, and a registry its releases. Wolfi's security database dates none of its
// own, so a fix that it alone lists is in a note too, whoever took it out of the file.
//
// A registry or module proxy that update-policy.yaml names in place of a public one is asked
// in its place. A note of the receipt names each, since a change that edits both files could
// have one say what it edited in the other.
//
// It reads the network, so it can fail when a source does not answer: it could not run then,
// nor without the file, nor when the file names a day still to come. A file that an older
// release of Advisories wrote in another form fails: write it again.
// +check
// +cache="session"
func (p *Pins) AdvisoriesEdited(ctx context.Context, ws *dagger.Workspace) error {
	source, err := directory.Resolved(ctx, ws, advisoriesEditedFiles)
	if err != nil {
		return fmt.Errorf("find the pins: %w", err)
	}

	pinned := treedirectory.Tree{Directory: source}

	asking, err := p.asking(ctx, pinned)
	if err != nil {
		return err
	}

	return advisoriesEdited(asking, fetch.RetryClient, pinned)
}

// advisoriesEdited is AdvisoriesEdited of source, asking through client.
func advisoriesEdited(ctx context.Context, client *http.Client, source tree.Tree) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("pins advisories-edited", version)

	if err == nil {
		err = judgeEdited(ctx, run, client, source)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// judgeEdited fills run with what the advisories of source say that no source of advisories
// did, and notes what one has changed since.
func judgeEdited(
	ctx context.Context, run *sarif.Run, client *http.Client, source tree.Tree,
) error {
	written, err := writtenOn(ctx, source)
	if err != nil {
		return err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return err
	}

	if others := rules.Registries(); len(others) > 0 {
		note(run, otherRegistriesID, policy.File+" has these read in place of the public "+
			"ones, so what they say was not compared with that: "+strings.Join(others, ", "))
	}

	old, err := tooOld(written, time.Now())
	if err != nil {
		return err
	}

	contents, err := source.Contents(ctx, floors.File)
	if err != nil {
		return fmt.Errorf("read %s: %w", floors.File, err)
	}

	compared, err := advisories.Differences(ctx, client, []byte(contents), source)
	if err != nil {
		return err
	}

	if len(compared.Packages) == 0 {
		return errors.New("nothing was judged: the workspace pins no package that a source of " +
			"advisories reads")
	}

	var (
		found   []finding
		more    int
		excused bool
	)

	for _, d := range compared.Differences {
		says := d.Source + " " + d.ID + " " + d.Says

		switch {
		case d.Since != "":
			excused = true

			note(run, changedSinceID, says+": since "+floors.File+" was written, "+d.Since+
				" may have changed")
		case len(found) == maxDifferences:
			more++
		default:
			found = append(found, finding{uri: floors.File, rule: editedAdvisoriesRule, message: says +
				": the source has not changed that since the file was written, so the file was edited, " +
				"or an older release of the generator wrote it: write it again with the advisories " +
				"generator"})
		}
	}

	// The day is the file's own word. One set far back would excuse every edit.
	if excused {
		found = append(found, old...)
	}

	if more > 0 {
		found = append(found, finding{
			uri: floors.File, rule: editedAdvisoriesRule,
			message: fmt.Sprintf("%d more differ like that", more),
		})
	}

	outcome.Reported(run, outcome.KindFile, floors.File)
	judge(run, found)

	return nil
}
