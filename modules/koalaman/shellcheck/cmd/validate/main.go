// Package main is a Dagger module that checks every hand-written shell script
// of the workspace, and the shell blocks of its Markdown, with ShellCheck.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/shellcheck-validate/internal/dagger"
	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
	"dagger/shellcheck-validate/internal/dagger/clients/shfmt"
)

// ShellcheckValidate checks the workspace's shell scripts, and the shell blocks
// of its Markdown, with ShellCheck.
type ShellcheckValidate struct{}

// scriptsFiles is what the check of each script reads: the script, and
// ShellCheck's configuration.
var scriptsFiles = declaration.Files{
	Collection: script.Files,
	Inputs:     []string{"**/.shellcheckrc"},
}

// Scripts returns the workspace's hand-written shell scripts, each checked by
// a check of its own that holds only the script.
func (*ShellcheckValidate) Scripts(ctx context.Context, ws *dagger.Workspace) (*Scripts, error) {
	paths, root, err := collection.Root(ctx, ws, scriptsFiles)
	if err != nil {
		return nil, err
	}

	return &Scripts{Paths: paths, Root: root}, nil
}

// Scripts are the workspace's hand-written shell scripts, keyed by path.
// +collection
type Scripts struct {
	// Paths are the scripts' paths, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any script's check may read.
	Root *dagger.Directory
}

// Script returns the shell script at path.
// +get
func (s *Scripts) Script(ctx context.Context, path string) (*Script, error) {
	source, err := collection.Source(ctx, s.Root, scriptsFiles, path)
	if err != nil {
		return nil, err
	}

	return &Script{Path: path, Source: source}, nil
}

// Script is one shell script.
type Script struct {
	// Path is the script's path, relative to the workspace.
	Path string
	// Source holds the script and ShellCheck's configuration.
	Source *dagger.Directory
}

// Lint fails when ShellCheck finds a problem in the script or cannot check it.
//
// It cannot when the .shellcheckrc that governs the script holds a key or a
// value ShellCheck does not know, which ShellCheck itself says nothing of: a
// misspelled one would leave the script held to other rules than its workspace
// asked for.
//
// The script is checked only when shfmt takes it for one, by its extension or
// by a shebang on its first line that names a shell; one it does not take
// examined nothing, so it could not run. Its receipt names ShellCheck's
// release and what it found, on the error when the check fails and in the
// trace either way.
// +check
func (s *Script) Lint(ctx context.Context) error {
	run := s.lintRun(ctx, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// LintReport returns the SARIF 2.1.0 log of the run Lint judges, however it
// ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined.
//
// ShellCheck does not say which files it read, so the script is listed as one
// it was given, never as one it reported.
func (s *Script) LintReport(
	ctx context.Context,
	// A value made for this one run. ShellCheck runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := s.lintRun(ctx, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("lint.sarif", log), nil
}

// lintRun returns the receipt of a run of ShellCheck on the script, however it
// ended, given nonce when the caller made one.
func (s *Script) lintRun(ctx context.Context, nonce string) *sarif.Run {
	run, err := s.examine(ctx, nonce)
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}

// examine runs ShellCheck on the script and returns its receipt, and why it
// could not, if it could not.
func (s *Script) examine(ctx context.Context, nonce string) (*sarif.Run, error) {
	version, err := shellcheck.New().Pinned(ctx)
	run := outcome.NewRun("shellcheck", version)

	if err != nil {
		return run, err
	}

	files, err := s.taken(ctx)
	if err != nil {
		return run, err
	}

	outcome.Given(run, outcome.KindFile, files...)

	if len(files) == 0 {
		run.Invocations[0].WithExecutionSuccessful(true)

		return run, nil
	}

	return run, check(ctx, run, s.Source, nonce, files)
}

// taken returns the script's path when shfmt takes it for one, and nothing
// otherwise.
func (s *Script) taken(ctx context.Context) ([]string, error) {
	out, err := shfmt.New(shfmt.ShfmtOpts{Source: s.Source, Args: script.Find()}).Run(ctx)
	if err != nil {
		return nil, fmt.Errorf("find shell scripts: %w", err)
	}

	return script.Listed(out), nil
}

// check runs ShellCheck on files, the scripts of source, which one directory
// holds, and fills run with what it found. It returns why it could not run, if
// it could not. It runs again for a nonce it was not given before.
func check(
	ctx context.Context, run *sarif.Run, source *dagger.Directory, nonce string, files []string,
) error {
	if err := configured(ctx, source, files[0]); err != nil {
		return err
	}

	ctr := shellcheck.New(shellcheck.ShellcheckOpts{Source: source}).Ctr()
	ran := declaration.WithNonce(ctr, nonce).WithExec(
		append([]string{formatFlag}, files...),
		core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny},
	)

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return err
	}

	invocation := run.Invocations[0].WithExitCode(code)

	if code != 0 && code != findingsExitCode {
		stderr, _ := ran.Stderr(ctx)

		return fmt.Errorf("shellcheck exited %d: %s", code, stderr)
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return err
	}

	if run.Results, err = results(stdout); err != nil {
		return err
	}

	if (code == findingsExitCode) != (len(run.Results) > 0) {
		return fmt.Errorf("shellcheck exited %d with %d comments", code, len(run.Results))
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}

// formatFlag has ShellCheck print its comments as JSON, which parse reads.
const formatFlag = "--format=json1"

// findingsExitCode is the status ShellCheck exits with when it found
// problems; 0 is none, and any other status says it could not check every
// file, as its manual's RETURN VALUES says.
const findingsExitCode = 1

// configCode is the code of ShellCheck's comment that it could not read a
// .shellcheckrc, https://www.shellcheck.net/wiki/SC1134. It then checks the
// script without that configuration, and exits as it does for a problem in the
// script.
const configCode = 1134

// comment is one comment of ShellCheck's json1 output.
type comment struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// parse returns the comments of ShellCheck's json1 output, stdout. Output that
// does not parse, or has no list of them, is an error, never no comments.
func parse(stdout string) ([]comment, error) {
	var out struct {
		Comments *[]comment `json:"comments"`
	}

	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		return nil, fmt.Errorf("read shellcheck's json1 output: %w", err)
	}

	if out.Comments == nil {
		return nil, fmt.Errorf("shellcheck's json1 output has no comments: %q", stdout)
	}

	return *out.Comments, nil
}

// results reads ShellCheck's json1 output, stdout, as results: each comment's
// code, message and place. Output that does not parse is an error, never no
// results, and so is a .shellcheckrc ShellCheck could not read: it did not hold
// the script to the rules the workspace asked for. The error is ShellCheck's
// message, which names the file and line.
func results(stdout string) ([]*sarif.Result, error) {
	comments, err := parse(stdout)
	if err != nil {
		return nil, err
	}

	found := make([]*sarif.Result, 0, len(comments))
	for _, c := range comments {
		if c.Code == configCode {
			return nil, fmt.Errorf("shellcheck rejected the configuration: %s", c.Message)
		}

		found = append(found, sarif.NewRuleResult("SC"+strconv.Itoa(c.Code)).
			WithMessage(sarif.NewTextMessage(c.Message)).
			AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(c.File)).
				WithRegion(sarif.NewRegion().WithStartLine(c.Line)))))
	}

	return found, nil
}
