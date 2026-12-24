// Package main is a Dagger module that checks the workspace, and the commits a
// change adds, for secrets with betterleaks.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/betterleaks-validate/internal/dagger"
	"dagger/betterleaks-validate/internal/dagger/clients/betterleaks"
)

// configs are the files betterleaks reads its rules from, in its order:
// .betterleaks.toml, then .gitleaks.toml. Without either it runs its default
// rules. A workspace may have neither, so they are read through a glob, which
// a path that must be there is not.
var configs = []string{".betterleaks.toml", ".gitleaks.toml"}

// configsPattern is a glob that matches both configs. Dagger's include patterns
// do not expand braces, so a pattern naming exactly the two would match
// neither; this one may match other files, which configOf never reads.
const configsPattern = ".*leaks.toml"

// findingsExitCode is the status betterleaks exits with when it finds a
// secret, as its --exit-code sets it: 0 is clean, and any other status is a
// failure to run, as 1 is when its configuration does not load and 2 when it
// panics. Its documentation gives the flag as the exit code when leaks have
// been encountered.
const findingsExitCode = 3

// BetterleaksValidate checks the workspace, and the commits a change adds, for
// secrets with betterleaks.
type BetterleaksValidate struct{}

// secretsFiles is what Secrets reads: every file, since a secret may be in any.
var secretsFiles = declaration.Files{Inputs: declaration.AllFiles}

// Secrets fails when betterleaks finds a secret in a file of the workspace.
//
// It scans the files Git would commit, with the workspace's configuration, or
// betterleaks's default rules when it has none. Each finding is reported with
// its file and line and the secret redacted, and none is sent to a provider to
// validate it. A run that fails to start or to load its configuration could
// not run, which is never a finding. The commits are scanned by Commits.
// +check
func (*BetterleaksValidate) Secrets(ctx context.Context, ws *dagger.Workspace) error {
	run := secretsRun(ctx, ws, secretsFiles, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// SecretsReport returns the SARIF 2.1.0 log of the run Secrets judges, however
// it ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: each file, given, since
// betterleaks does not say what it read.
func (*BetterleaksValidate) SecretsReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. betterleaks runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := secretsRun(ctx, ws, secretsFiles, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("secrets.sarif", log), nil
}

// secretsRun returns the receipt of a scan of the files declared names, however
// it ended, given nonce when the caller made one.
func secretsRun(
	ctx context.Context, ws *dagger.Workspace, declared declaration.Files, nonce string,
) *sarif.Run {
	src := declared.Source(ws)

	files, err := src.Glob(ctx, "**/*")
	if err != nil {
		return unscanned(ctx, err)
	}

	examined := slices.DeleteFunc(files, func(f string) bool { return strings.HasSuffix(f, "/") })

	return scan(ctx, source{src, nonce}, []string{"dir", "."}, outcome.KindFile, examined)
}

// flags are what each scan runs betterleaks with: its findings as a SARIF
// report on stdout, each secret redacted, and its findings status.
var flags = []string{
	"--no-banner", "--no-color", "--redact", "--report-format=sarif", "--report-path=-",
	"--exit-code=" + strconv.Itoa(findingsExitCode),
}

// commitsFiles is what Commits reads: the history it scans HEAD's commits in,
// and the workspace's configuration.
var commitsFiles = declaration.Files{Inputs: []string{configsPattern}, History: true}

// Commits fails when betterleaks finds a secret in a commit HEAD adds.
//
// The tree's scan misses a secret one commit adds and a later one removes,
// though it stays in the history. Commits scans each commit HEAD adds with
// betterleaks git, the same rules and the same redaction as Secrets, in the
// repository's own history, which Dagger gives as a self-contained .git for
// HEAD. The commits are those the commit-message checks read: of a merge, such
// as the one a forge checks a pull request at, every commit the merge brings in
// over its first parent; of any other commit, HEAD alone.
// +check
func (*BetterleaksValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	run := commitsRun(ctx, ws, commitsFiles, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// CommitsReport returns the SARIF 2.1.0 log of the run Commits judges, however
// it ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: the commits, by their
// range, given, since betterleaks does not say what it read.
func (*BetterleaksValidate) CommitsReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. betterleaks runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := commitsRun(ctx, ws, commitsFiles, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("commits.sarif", log), nil
}

// commitsRun returns the receipt of a scan of the commits HEAD adds, which
// reads what files declares, however it ended, given nonce when the caller made
// one.
func commitsRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files, nonce string,
) *sarif.Run {
	repo := files.Git(ws)

	options, err := headLogOptions(ctx, repo.Head().TargetCommit())
	if err != nil {
		return unscanned(ctx, err)
	}

	src := files.Source(ws).WithDirectory(".git", repo.Directory())

	// What it examines is the commits, named by the range git log reads.
	return scan(ctx, source{src, nonce}, []string{"git", "--log-opts=" + options, "."},
		outcome.KindGitCommits, []string{"git:" + options[strings.LastIndex(options, " ")+1:]})
}

// unscanned returns the receipt of a scan that could not start, with err as why.
func unscanned(ctx context.Context, err error) *sarif.Run {
	version, pinErr := betterleaks.New().Pinned(ctx)
	run := outcome.NewRun("betterleaks", version)
	outcome.Failed(run, declaration.Explain(errors.Join(err, pinErr)))

	return run
}

// source is what a scan reads, and the nonce it is given when its caller made
// one.
type source struct {
	*core.Directory

	nonce string
}

// scan runs betterleaks with args on src, which examines examined, and
// returns its receipt, however it ended: clean, findings, or could not run.
func scan(
	ctx context.Context, src source, args []string, kind outcome.Kind, examined []string,
) *sarif.Run {
	run, err := examine(ctx, src, args, kind, examined)
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}

// examine runs betterleaks with args on src, which examines examined, and
// returns its receipt, and why it could not run, if it could not: 0 is clean,
// findingsExitCode is the results of its SARIF report, and any other status
// could not run, with what it printed on stderr as the reason. It passes the
// first of configs src has as betterleaks's --config, and none when src has
// neither.
func examine(
	ctx context.Context, src source, args []string, kind outcome.Kind, examined []string,
) (*sarif.Run, error) {
	l := betterleaks.New(betterleaks.BetterleaksOpts{Source: src.Directory})

	version, err := l.Pinned(ctx)
	run := outcome.NewRun("betterleaks", version)

	if err != nil {
		return run, err
	}

	outcome.Given(run, kind, examined...)

	invocation := run.Invocations[0]

	config, err := configOf(ctx, src.Directory)
	if err != nil {
		return run, err
	}

	ran := declaration.WithNonce(l.Ctr(), src.nonce).WithExec(
		slices.Concat(args[:1], flags, config, args[1:]),
		core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return run, err
	}

	invocation.WithExitCode(code)

	if code != 0 && code != findingsExitCode {
		stderr, _ := ran.Stderr(ctx)

		return run, fmt.Errorf("betterleaks exited %d: %s", code, stderr)
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return run, err
	}

	if run.Results, err = results(stdout); err != nil {
		return run, err
	}

	if (code == findingsExitCode) != (len(run.Results) > 0) {
		return run, fmt.Errorf("betterleaks exited %d with %d findings", code, len(run.Results))
	}

	invocation.WithExecutionSuccessful(true)

	return run, nil
}

// configOf returns the --config flag naming the first of configs src has, or
// none when it has neither. betterleaks v1.10.1 does not find either itself in
// the directory it scans, so the flag names it.
func configOf(ctx context.Context, src *core.Directory) ([]string, error) {
	for _, c := range configs {
		found, err := src.Exists(ctx, c)
		if err != nil {
			return nil, err
		}

		if found {
			return []string{"--config=" + c}, nil
		}
	}

	return nil, nil
}

// results returns the results of report, the SARIF report betterleaks
// writes, of its one run.
func results(report string) ([]*sarif.Result, error) {
	var r sarif.Report
	if err := json.Unmarshal([]byte(report), &r); err != nil {
		return nil, fmt.Errorf("read betterleaks's SARIF report: %w", err)
	}

	if len(r.Runs) != 1 || r.Runs[0] == nil {
		return nil, fmt.Errorf("betterleaks's SARIF report has %d runs, want 1", len(r.Runs))
	}

	if r.Runs[0].Results == nil {
		return []*sarif.Result{}, nil
	}

	return r.Runs[0].Results, nil
}

// headLogOptions returns the git log options of the commits commit adds.
func headLogOptions(ctx context.Context, commit *core.GitCommit) (string, error) {
	sha, err := commit.SHA(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD: %w", err)
	}

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's parents: %w", err)
	}

	return logOptions(sha, parents), nil
}

// logOptions returns the git log options that list the commits head, whose
// parents are parents, adds: those reachable from head but not from its first
// parent, or head alone when it has none. They keep the file changes
// betterleaks git reads by default, which options of its own replace.
func logOptions(head string, parents []string) string {
	const changes = "--full-history --diff-filter=tuxdb "

	if len(parents) == 0 {
		return changes + "--max-count=1 " + head
	}

	return changes + parents[0] + ".." + head
}
