// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// extracted ends the ID of the notification that names a file CodeQL read, after the
// language, as go/diagnostics/successfully-extracted-files.
const extracted = "/diagnostics/successfully-extracted-files"

// errPart is why a run that analyzed only part of the code could not run.
var errPart = errors.New("it analyzed only part of the code")

// judge fills run with what log, the SARIF log of a scan, says: the files that CodeQL read
// and what it found in them.
//
// It returns errPart when CodeQL left code out, as where it could not load a package. It
// exits 0 then, and says so only in a notification of the log, at the level error. What it
// found in the rest is in the error, since a run that could not run states no results.
func judge(run *sarif.Run, log string) error {
	found, err := outcome.Results(log)
	if err != nil {
		return err
	}

	read, err := sarif.FromString(log)
	if err != nil {
		return fmt.Errorf("read the SARIF log: %w", err)
	}

	var left []string

	for _, invocation := range read.Runs[0].Invocations {
		for _, n := range invocation.ToolExecutionNotifications {
			if n.Level == "error" {
				left = append(left, line(n.Message))
			}

			if n.Descriptor == nil || !strings.HasSuffix(text(n.Descriptor.ID), extracted) {
				continue
			}

			for _, l := range n.Locations {
				outcome.Reported(run, outcome.KindFile, fileOf(l))
			}
		}
	}

	if len(left) > 0 {
		slices.Sort(left)

		return partly(slices.Compact(left), found)
	}

	run.Results = found
	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// partly returns errPart with left, what CodeQL says it left out, and found, what it found
// in the rest.
func partly(left []string, found []*sarif.Result) error {
	if len(found) > 0 {
		left = append(left, "In the rest it found:")
	}

	for _, r := range found {
		where := "?"
		if len(r.Locations) > 0 {
			where = fileOf(r.Locations[0])
		}

		left = append(left, where+": "+text(r.RuleID)+": "+line(r.Message))
	}

	return fmt.Errorf("%w:\n%s", errPart, strings.Join(left, "\n"))
}

// fileOf returns the file of location, or "?" when it names none.
func fileOf(location *sarif.Location) string {
	physical := location.PhysicalLocation
	if physical == nil || physical.ArtifactLocation == nil || physical.ArtifactLocation.URI == nil {
		return "?"
	}

	return *physical.ArtifactLocation.URI
}

// line returns the text of message on one line, since CodeQL names each source on a line of
// its own.
func line(message *sarif.Message) string {
	if message == nil {
		return ""
	}

	return strings.Join(strings.Fields(text(message.Text)), " ")
}

// text returns what s points to, or "" when it is unset.
func text(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
