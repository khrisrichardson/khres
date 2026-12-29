// Package main is a Dagger module of the workspace's own generators: pins and
// the READMEs' reference tables.
// Dagger runs generators in parallel against the same workspace, so a
// generator per pin transformer could not build on another's output; Pins runs
// the pin transformers in order, each on the previous one's result, moves the
// pins to the versions they find, and returns a single diff.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"os"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/transform/internal/dagger"
	gotool "dagger/transform/internal/dagger/clients/golang"
	"dagger/transform/moves"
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

	// +private
	ReleaseAgeDays int

	// +private
	PrivateModules *dagger.Directory

	// +private
	OneVersionGroups []string

	// +private
	AnyVersionGroups []string
}

// New takes the credentials the transformers may need, and what pins follows.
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
	// How many days ago a release must have been published for pins to move a pin to
	// it, counted from the start of today in UTC.
	// +optional
	// +default=3
	releaseAgeDays int,
	// The Go modules that update-policy.yaml's env names as private, laid out as a Go
	// module proxy serves them, so that docs and apply-requirements need no access to
	// their hosts. One that is not there is fetched from its own host.
	// +optional
	privateModules *dagger.Directory,
	// The groups of update-policy.yaml, each by its groupName, whose pins are to be at one
	// version. Apply reports one whose pins are not.
	// +optional
	oneVersionGroups []string,
	// The groups whose pins need not be at one version, though they are now. Those of a
	// group in neither list stay at one version while they are at one.
	// +optional
	anyVersionGroups []string,
) *Transform {
	return &Transform{
		SSHPrivateKey:  sshPrivateKey,
		DockerConfig:   dockerConfig,
		NpmToken:       npmToken,
		GitHubToken:    githubToken,
		ReleaseAgeDays: releaseAgeDays,
		PrivateModules: privateModules,

		OneVersionGroups: oneVersionGroups,
		AnyVersionGroups: anyVersionGroups,
	}
}

// pinsFiles is what Pins reads, every file a setter may be in and the pin
// transformers it runs, and what it writes: the values of the setters that name
// a source, and of the pins Go files mark. It follows the network, so no change affects it.
var pinsFiles = declaration.Files{
	Inputs:  declaration.AllFiles,
	Network: true,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/*.yaml", "**/*.yml"},
		Part: khrespins.SourceSetters(),
	}, {
		Kind: declaration.Shared, Paths: []string{"**/*.go"}, Part: khrespins.GoPins(),
	}},
}

// Pins brings every pinned version in the workspace up to date.
//
// It looks the pins up as Lookup does, and moves them to what that finds as Apply
// does, which confirms each version at its source again before it writes it.
//
// To look them up, it runs every pin transformer the workspace has: each KRM
// function the kustomize module finds that pins a setter of the workspace, as its
// Claims say. Each runs on the output of the one before, and after those its
// module depends on, so Git tags come first. A pin moves only to a release
// published at least releaseAgeDays before the day it runs, since a compromised
// release is usually found and pulled within days, and to none without a known
// date. One whose new image or GitHub release asset its signature rule rejects,
// such as a release published unsigned, is held, and so is one whose publisher
// withdrew the new version. The next run tries again.
//
// No pin moves when one could not be looked up or confirmed, or when its source
// does not have what the lookup found, and the error names every such pin. For
// each source whose pins moved or held, Pins prints a line on standard error
// saying why, which UpgradeNotes reads.
// +generate
// +cache="session"
func (t *Transform) Pins(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, pinsFiles, &cs, &err)

	source := pinsFiles.Source(ws)

	pinned, records, err := moves.Pins(ctx, t.host(), treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	for i := range records {
		line, err := records[i].Line()
		if err != nil {
			return nil, err
		}

		fmt.Fprintln(os.Stderr, line)
	}

	return pinned.Directory.Changes(source), nil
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
			shell, "] | " + moves.RecordPrefix + "{",
		}).
		Stdout(ctx)
	if err != nil {
		return "", err
	}

	records, err := moves.ParseRecords(contents)
	if err != nil {
		return "", err
	}

	return moves.RenderRecords(records), nil
}

// shell is the shell a script runs in, by name, and the name it runs under.
const shell = "sh"
