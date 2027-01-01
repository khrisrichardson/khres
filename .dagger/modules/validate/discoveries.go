// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/validate/discoveries"
	"dagger/validate/internal/dagger"
)

// discoveriesFiles is what Discoveries reads.
var discoveriesFiles = discoveries.Files

// kindDiscovery is what a receipt calls each input of Discoveries, named by its stand-in,
// as go:modules.
const kindDiscovery outcome.Kind = "discovery"

// Discoveries fails when a registered discovery breaks a rule that a plan rests on.
//
// It fails too when one can't be judged, or none finds a file.
//
// A discovery says which files a check reads, and a collection which items it has. One
// that varies, reads a file it doesn't name, or passes over what it can't read gives a
// plan that leaves out a check. This holds each that is registered to discoverytest's
// rules, on the workspace's own files, where the tests of its package use planted ones.
//
// Its receipt examines each discovery that finds a file, and finds each rule it breaks.
// It notes each rule that no file of the workspace shows, and each discovery that finds
// no file.
// +check
func (*Validate) Discoveries(ctx context.Context, ws *dagger.Workspace) error {
	return judgeDiscoveries(ctx, discoveriesFiles.Source(ws), discovery.Registered())
}

// judgeDiscoveries returns the error of Discoveries' receipt, of registered on src.
func judgeDiscoveries(
	ctx context.Context, src *dagger.Directory, registered []discovery.Discovery,
) error {
	return keep(ctx, "validate discoveries", func(run *sarif.Run) (err error) {
		// Each is run many times over the same files, so they are read here, not asked
		// of Dagger one by one.
		files := directory.NewFiles(ctx, src)

		defer func() { err = errors.Join(err, files.Close()) }()

		judgment, err := discoveries.Judge(ctx, tree.FS{FS: files}, registered)
		if err != nil {
			return err
		}

		outcome.Reported(run, kindDiscovery, judgment.Judged...)
		judge(run, judgment.Found)

		note := func(id, text string) {
			run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().
				WithLevel("note").
				WithDescriptor(sarif.NewReportingDescriptorReference().WithID(id)).
				WithMessage(sarif.NewTextMessage(text)))
		}

		for _, text := range judgment.Notes {
			note("rule-not-shown", text)
		}

		if len(judgment.Absent) > 0 {
			note("found-no-file", "these found no file here: "+strings.Join(judgment.Absent, ", "))
		}

		return nil
	})
}
