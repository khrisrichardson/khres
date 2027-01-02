// Package main is a Dagger module that checks, with apidiff, that a release
// announces each break of a Go library's exported API.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"slices"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/breaking"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/exp-validate/internal/dagger"
	"dagger/exp-validate/internal/dagger/clients/apidiff"
	planner "dagger/exp-validate/internal/dagger/clients/release"
)

// ExpValidate checks the workspace's Go libraries with apidiff.
type ExpValidate struct {
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// New returns the checks.
func New(
	// The Go modules to ask no public host about, a value of GOPRIVATE, such as
	// example.com/team: the one the update policy states, when it does.
	// +optional
	private string,
	// Those modules, laid out as a Go module proxy serves them, so that the check
	// needs no access to their hosts. One that is not there is fetched from its own.
	// +optional
	privateModules *dagger.Directory,
	// Where to read the other modules, a value of GOPROXY, such as
	// https://go.example.com/mirror: the one the update policy states, when it does.
	// +optional
	moduleProxy string,
	// The checksum database to check them by, a value of GOSUMDB: the one the update
	// policy states, when it does.
	// +optional
	checksumDatabase string,
) *ExpValidate {
	return &ExpValidate{
		Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// exportedAPIFiles is what ExportedAPI reads: the Go packages; dagger.toml,
// which tells a Dagger module below a library from the library's own packages;
// and the history, from which the release module finds the newest release and
// HEAD's message is read.
var exportedAPIFiles = declaration.Files{
	Inputs:  slices.Concat(gomodule.PackageFiles, []string{declaration.Config}),
	History: true,
}

// ExportedAPI fails when HEAD breaks a Go library's exported API unmarked.
//
// It fails when HEAD's commit breaks the exported API of a library module in a
// way that can stop a caller compiling, and its message is not marked breaking,
// with ! or a BREAKING CHANGE footer. A consumer imports a library's packages
// and learns of a break from the release notes, which list the commits marked
// breaking, and from the version the mark moves.
//
// The libraries are those of the newest release, as the release module's plan
// finds it: each module that another one of the workspace required there, and each with
// no program that had a package another repository can import. Each one's API is
// compared with the release's twice, from HEAD and from its first parent. A break
// HEAD shows and its parent does not is HEAD's own; one its parent shows already was
// judged when it landed. A module HEAD does not reach,
// whose packages read the same files at both, has none of HEAD's own, so it is
// not loaded. A break is what apidiff reports as incompatible: a removed or
// renamed identifier or package, a changed signature, or a method added to an
// interface; a removed or renamed module is one too. Internal packages and
// commands, which no other module can import, are left out.
//
// Its receipt names the release it compared against and the libraries it
// compared. A repository with no tag at all has not released, so the check
// passes, and its receipt notes that nothing was compared. A shallow clone with
// no tag cannot run, since it may have left the tags out, and neither can a
// repository whose tags name no release.
// +check
func (v *ExpValidate) ExportedAPI(ctx context.Context, ws *dagger.Workspace) error {
	run, err := v.receipt(ctx, exportedAPIFiles.Workspace(ws), exportedAPIFiles.Git(ws))
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// receipt returns ExportedAPI's receipt for the workspace ws, whose Git
// state is git, and why it could not run, if it could not.
func (v *ExpValidate) receipt(
	ctx context.Context, ws *dagger.Workspace, git *core.WorkspaceGit,
) (*sarif.Run, error) {
	pinned, err := apidiff.New().Pinned(ctx)
	run := outcome.NewRun("apidiff", pinned)

	if err != nil {
		return run, err
	}

	previous, err := planner.New().Plan(ws).Previous(ctx)
	if err != nil {
		return run, err
	}

	history, err := breaking.Read(ctx, run, git, previous)
	if history == nil || err != nil {
		return run, err
	}

	src, err := directory.Resolved(ctx, ws, exportedAPIFiles)
	if err != nil {
		return run, err
	}

	was, err := v.readAt(ctx, history.Release.Tree())
	if err != nil {
		return run, fmt.Errorf("%s: %w", previous, err)
	}

	libraries, err := was.libraries(ctx)
	if err != nil {
		return run, fmt.Errorf("%s: %w", previous, err)
	}

	if len(libraries) == 0 {
		return run, fmt.Errorf("%s has no library, so no API was compared: leave this out of "+
			"what this workspace runs, or give it one", previous)
	}

	is, err := v.readAt(ctx, src)
	if err != nil {
		return run, err
	}

	// With no parent, every break is HEAD's own.
	parent := was
	if history.Parent != nil {
		if parent, err = v.readAt(ctx, history.Parent.Tree()); err != nil {
			return run, fmt.Errorf("HEAD's parent: %w", err)
		}
	}

	before, now, err := breaks(ctx, libraries, was, parent, is)
	if err != nil {
		return run, err
	}

	outcome.Given(run, outcome.KindDirectory, was.dirsOf(libraries)...)
	breaking.Judge(run, history, before, now)

	return run, nil
}
