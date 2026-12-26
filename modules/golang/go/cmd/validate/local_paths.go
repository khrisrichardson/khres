// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"golang.org/x/mod/modfile"

	"dagger/go-validate/internal/dagger"
)

// localPathsFiles is what LocalPaths reads: HEAD's commit, and nothing of the working
// tree.
var localPathsFiles = declaration.Files{History: true}

const (
	// goWorks are the go.work files of a commit.
	goWorks = "**/go.work"
	// commitProperty is the property of LocalPaths' run that names the commit it read.
	commitProperty = "commit"
)

// LocalPaths fails when HEAD's commit builds from a directory outside the repository.
//
// A replace directive of a go.mod or a go.work, or a use directive of a go.work,
// can name a directory, such as a checkout of a dependency beside this one. Outside
// the repository that directory is on its author's machine alone, so no one else
// can build the commit. An absolute path is outside it wherever it leads. One to a
// directory of the repository passes.
//
// It reads HEAD's commit, never the working tree, so an override there passes until
// it is committed. Of a pull request it reads the merge a forge checks it at.
// Its receipt examines each go.mod and go.work of the commit, the generated ones
// too, and finds each such path, at its line.
// +check
func (*GoValidate) LocalPaths(ctx context.Context, ws *dagger.Workspace) error {
	run := localPathsRun(ctx, ws, localPathsFiles)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// LocalPathsReport returns the SARIF 2.1.0 log of the run LocalPaths judges,
// however it ended: clean, with findings, or could not run, which only its
// invocation's executionSuccessful tells apart. A check that passes returns
// nothing, so this is where a caller reads what a clean one examined: each go.mod
// and go.work of HEAD's commit, which the run's commit property names.
func (*GoValidate) LocalPathsReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. The check runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := localPathsRun(ctx, ws, localPathsFiles)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("local-paths.sarif", log), nil
}

// localPathsRun returns the receipt of LocalPaths, which reads what files declares,
// however it ended.
func localPathsRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files,
) *sarif.Run {
	commit := files.Git(ws).Head().TargetCommit()

	return receipt(ctx, "go-validate local-paths", func(run *sarif.Run) error {
		sha, err := commit.SHA(ctx)
		if err != nil {
			return fmt.Errorf("read HEAD's hash: %w", err)
		}

		outcome.Property(run, commitProperty, "git:"+sha)

		return localPaths(ctx, commit.Tree(), run)
	})
}

// localPaths fills run with each go.mod and go.work of src, and each path in one that
// leads out of src, and returns why it could not run, if it could not.
func localPaths(ctx context.Context, src *core.Directory, run *sarif.Run) error {
	var (
		judged []string
		found  []finding
	)

	for _, pattern := range []string{module.GoMods, goWorks} {
		files, err := src.Glob(ctx, pattern)
		if err != nil {
			return fmt.Errorf("find %s: %w", pattern, err)
		}

		for _, file := range files {
			contents, err := src.File(file).Contents(ctx)
			if err != nil {
				return fmt.Errorf("read %s: %w", file, err)
			}

			outside, err := outsidePaths(file, []byte(contents))
			if err != nil {
				return err
			}

			judged = append(judged, file)
			found = append(found, outside...)
		}
	}

	if len(judged) == 0 {
		return errors.New("HEAD's commit has no go.mod or go.work, so no path was checked")
	}

	outcome.Reported(run, outcome.KindFile, judged...)
	judge(run, "path-outside-repository", found)

	return nil
}

// outsidePaths returns each directive of file, a go.mod or a go.work at its path in
// the repository, whose contents are data, that names a directory outside the
// repository, at its line.
func outsidePaths(file string, data []byte) ([]finding, error) {
	var (
		replaces []*modfile.Replace
		uses     []*modfile.Use
	)

	if path.Base(file) == "go.work" {
		f, err := modfile.ParseWork(file, data, nil)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		replaces, uses = f.Replace, f.Use
	} else {
		f, err := modfile.Parse(file, data, nil)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		replaces = f.Replace
	}

	var found []finding

	judged := func(directive, dir string, line *modfile.Line) {
		if outsideRepository(path.Dir(file), dir) {
			found = append(found, finding{file: file, line: line.Start.Line, message: directive +
				" names " + dir + ", which is outside the repository, so no one else can build this commit"})
		}
	}

	for _, u := range uses {
		judged("use", u.Path, u.Syntax)
	}

	for _, r := range replaces {
		if modfile.IsDirectoryPath(r.New.Path) {
			judged("replace "+r.Old.Path, r.New.Path, r.Syntax)
		}
	}

	return found, nil
}

// outsideRepository reports whether dir, a path that a file in the directory from of
// the repository gives, is absolute, on Windows too, or leads out of the repository.
func outsideRepository(from, dir string) bool {
	if path.IsAbs(dir) || len(dir) > 1 && dir[1] == ':' {
		return true
	}

	to := path.Join(from, dir)

	return to == ".." || strings.HasPrefix(to, "../")
}
