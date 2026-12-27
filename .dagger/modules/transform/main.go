// Package main is a Dagger module of the workspace's own generators: pins and
// the READMEs' reference tables.
// Dagger runs generators in parallel against the same workspace, so a
// generator per pin transformer could not build on another's output; Pins runs
// the pin transformers in order, each on the previous one's result, and
// returns a single diff.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/transform/internal/dagger"
	gotool "dagger/transform/internal/dagger/clients/golang"
)

// Transform generates the workspace's pins and README reference tables.
type Transform struct {
	// +private
	SSHPrivateKey *dagger.Secret

	// +private
	DockerConfig *dagger.File

	// +private
	NpmToken *dagger.Secret

	// +private
	GitHubToken *dagger.Secret
}

// New takes the credentials the transformers may need.
func New(
	// SSH private key for private git remotes.
	// +optional
	sshPrivateKey *dagger.Secret,
	// Docker config file for private registries.
	// +optional
	dockerConfig *dagger.File,
	// npm token for private packages.
	// +optional
	npmToken *dagger.Secret,
	// GitHub token for GitHub's API, which limits unauthenticated reads to 60 an
	// hour; pins needs it when a setter names a release asset.
	// +optional
	githubToken *dagger.Secret,
) *Transform {
	return &Transform{
		SSHPrivateKey: sshPrivateKey,
		DockerConfig:  dockerConfig,
		NpmToken:      npmToken,
		GitHubToken:   githubToken,
	}
}

// pinsFiles is what Pins reads, every file a setter may be in and the pin
// transformers it runs, and what it writes: the values of the setters that name
// a source. It follows the network, so no change wakes it.
var pinsFiles = declaration.Files{
	Inputs:  declaration.AllFiles,
	Network: true,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/*.yaml", "**/*.yml"},
		Part: khrespins.SourceSetters(),
	}},
}

// Pins brings every pinned version in the workspace up to date.
//
// It runs every pin transformer the workspace has: each KRM function the
// kustomize module finds that pins a setter of the workspace, as its Claims
// say. Each runs on the output of the one before, and after those its module
// depends on, so Git tags come first. A transformer with no setter to update
// changes nothing. When one fails, the others still run, so the error names
// every source that could not be read, and no pin moves. A pin moved to an
// image or GitHub release asset that its signature rule rejects, such as a
// release published unsigned, stays where it was; the next run tries again. A
// pin moves only to a release published at least releaseAge before the day it
// runs: see releasedBefore. For each source whose pins moved or held, Pins
// prints a line on standard error saying why, which UpgradeNotes reads.
// +generate
// +cache="session"
func (t *Transform) Pins(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, pinsFiles, &cs, &err)

	source := pinsFiles.Source(ws)

	look, err := t.runTransformers(ctx, source)
	if err != nil {
		return nil, err
	}

	if err := look.err(); err != nil {
		return nil, err
	}

	return holdRejected(ctx, source, look.pinned, look.results)
}

// releaseAge is the release-age floor: how long a release must have been
// published before a pin moves to it. A compromised release is usually found
// and pulled within days, so the floor keeps one out of the weekly upgrade.
const releaseAge = 3 * day

// day is how long a day is, which the release-age floor's cutoff is rounded to.
const day = 24 * time.Hour

// releasedBefore returns the release-age floor's cutoff for a run at now, as
// RFC 3339: releaseAge before the start of now's day, in UTC, so every run of
// one day passes the pin transformers the same cutoff.
func releasedBefore(now time.Time) string {
	return now.UTC().Truncate(day).Add(-releaseAge).Format(time.RFC3339)
}

// holdRejected returns what the pin transformers changed of source, pinned,
// with each pin whose new release its signature rule rejects held, as holdPins
// holds it, and prints on standard error a pinRecord for each source whose pins
// moved or held, as results and holdPins say why.
func holdRejected(
	ctx context.Context, source, pinned *dagger.Directory, results []engineResult,
) (*dagger.Changeset, error) {
	h, err := holdPins(ctx, source, pinned)
	if err != nil {
		return nil, err
	}

	for _, r := range pinRecords(results, h.held, h.was, h.now) {
		line, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}

		fmt.Fprintln(os.Stderr, recordPrefix+string(line))
	}

	return h.out.Changes(source), nil
}

// UpgradeNotes returns, in Markdown, why each pin moved or held, from the log
// of one or more reconciles that ran Pins: a table for each reason, the moves
// past the release-age floor and the pins that held first. It returns nothing
// when the log holds no pin's record.
func (*Transform) UpgradeNotes(
	ctx context.Context,
	// The reconciles' log, as their standard error printed it.
	log *dagger.File,
) (string, error) {
	// A run's log can outgrow what File.contents reads, so only the lines
	// that can hold a record are read, which grep picks out; grep's exit 1
	// means none.
	contents, err := gotool.New().Ctr().
		WithMountedFile("/reconcile.log", log).
		WithExec([]string{
			shell, "-c", `grep -F "$1" /reconcile.log || [ $? -eq 1 ]`,
			shell, "] | " + recordPrefix + "{",
		}).
		Stdout(ctx)
	if err != nil {
		return "", err
	}

	records, err := parseRecords(contents)
	if err != nil {
		return "", err
	}

	return renderRecords(records), nil
}

// shell is the shell a script runs in, by name, and the name it runs under.
const shell = "sh"

// apply returns dir with changes applied, evaluating them so a failure is
// reported by the step that caused it.
func apply(
	ctx context.Context, dir *dagger.Directory, changes *dagger.Changeset,
) (*dagger.Directory, error) {
	if _, err := changes.Sync(ctx); err != nil {
		return nil, err
	}

	return dir.WithChanges(changes), nil
}
