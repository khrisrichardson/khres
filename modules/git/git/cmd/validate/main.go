// Package main is a Dagger module that checks the workspace for what a working
// tree leaves behind that should never reach a commit.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/git-validate/internal/dagger"
)

// GitValidate checks the workspace for what a working tree leaves behind that
// should never reach a commit.
type GitValidate struct{}

// conflictMarkersFiles is what ConflictMarkers reads: every file, since a
// conflict may be left in any.
var conflictMarkersFiles = declaration.Files{Inputs: declaration.AllFiles}

// ConflictMarkers fails when a file holds a conflict marker Git left.
//
// It fails too when it could not read the workspace.
//
// A line that is a conflict marker alone, or one followed by a space and a
// label, is one: the start of our side, the base, in diff3 style, or the end of
// theirs. The line between the sides is not looked for, since Markdown
// underlines a heading with it, and a binary file is skipped. Its receipt
// examines each text file it read, and finds each marker at its file and line.
// +check
func (*GitValidate) ConflictMarkers(ctx context.Context, ws *dagger.Workspace) error {
	run := conflictMarkersRun(ctx, ws, conflictMarkersFiles)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// ConflictMarkersReport returns the SARIF 2.1.0 log of the run ConflictMarkers
// judges, however it ended: clean, with findings, or could not run, which only
// its invocation's executionSuccessful tells apart. A check that passes returns
// nothing, so this is where a caller reads what a clean one examined: each text
// file it read.
func (*GitValidate) ConflictMarkersReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. The check runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := conflictMarkersRun(ctx, ws, conflictMarkersFiles)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("conflict-markers.sarif", log), nil
}

// conflictMarkersRun returns the receipt of ConflictMarkers, which reads what
// files declares, however it ended.
func conflictMarkersRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files,
) *sarif.Run {
	examined, found, err := find(ctx, ws, files, conflicts)

	return receipt(ctx, "git-validate conflict-markers", conflictMarker, examined, found, err)
}

// executablesFiles is what Executables reads: every file, since a build may
// leave its binary in any directory.
var executablesFiles = declaration.Files{Inputs: declaration.AllFiles}

// Executables fails when the workspace holds an executable binary.
//
// It fails too when it could not read the workspace.
//
// A go build without -o leaves one in its module's directory. A binary is
// known by its magic number, ELF, Mach-O or PE, not by its name or its mode,
// so one is found whatever its directory names it. A binary that .gitignore
// ignores is not read. Its receipt examines each file it read, and finds each
// binary with its format.
// +check
func (*GitValidate) Executables(ctx context.Context, ws *dagger.Workspace) error {
	examined, found, err := find(ctx, ws, executablesFiles, executables)

	run := receipt(ctx, "git-validate executables", executableBinary, examined, found, err)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// The rules the checks' results name.
const (
	conflictMarker   = "conflict-marker"
	executableBinary = "executable-binary"
)

// A hit is what a check found in a file: at a line of it, or, when line is 0,
// the whole file.
type hit struct {
	file string
	line int
	text string
}

// executables returns the file named file as a hit when contents are an
// executable binary, with its format; every file is read.
func executables(file string, contents []byte) (found []hit, read bool) {
	if format := executable(contents); format != "" {
		found = append(found, hit{file: file, text: "an executable binary, " + format})
	}

	return found, true
}

// receipt returns the receipt of check, which runs no tool but this
// module's own code: examined, the files it read, and found, a result of rule
// each. err, when reading the workspace failed, is why it could not run.
func receipt(
	ctx context.Context, check, rule string, examined []string, found []hit, err error,
) *sarif.Run {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun(check, version)

	if err == nil {
		err = versionErr
	}

	if err == nil {
		outcome.Reported(run, outcome.KindFile, examined...)
		judge(run, rule, found)
	} else {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}

// judge fills run with examined, the files a check read, and found, each
// result of rule at its file and, when it has one, its line.
func judge(run *sarif.Run, rule string, found []hit) {
	run.Results = []*sarif.Result{}

	for _, h := range found {
		location := sarif.NewPhysicalLocation().
			WithArtifactLocation(sarif.NewSimpleArtifactLocation(h.file))
		if h.line > 0 {
			location = location.WithRegion(sarif.NewRegion().WithStartLine(h.line))
		}

		run.Results = append(run.Results, sarif.NewRuleResult(rule).
			WithMessage(sarif.NewTextMessage(h.text)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(location)}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// find returns each regular file of the files of ws that files declares that
// of read, and what of found in them, given each file's path and contents.
func find(
	ctx context.Context,
	ws *dagger.Workspace,
	files declaration.Files,
	of func(path string, contents []byte) (found []hit, read bool),
) (examined []string, found []hit, rerr error) {
	dir, err := os.MkdirTemp("", "workspace")
	if err != nil {
		return nil, nil, err
	}
	defer func() { rerr = errors.Join(rerr, os.RemoveAll(dir)) }()

	if _, err = files.Source(ws).Export(ctx, dir); err != nil {
		return nil, nil, fmt.Errorf("export the workspace: %w", err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}

	defer func() { rerr = errors.Join(rerr, root.Close()) }()

	tree := root.FS()

	err = fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}

		contents, err := fs.ReadFile(tree, path)
		if err != nil {
			return err
		}

		hits, read := of(path, contents)
		if read {
			examined = append(examined, path)
		}

		found = append(found, hits...)

		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read the workspace: %w", err)
	}

	return examined, found, nil
}
