// Package main is a Dagger module that checks the workspace, the commits a change
// adds, and its whole history, for secrets with betterleaks.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"maps"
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

// configs are the files a workspace states its rules in, the first of them that it
// has: .betterleaks.toml, then .gitleaks.toml. Without either betterleaks runs its
// default rules. A workspace may have neither, so they are read through a glob,
// which a path that must be there is not.
var configs = []string{".betterleaks.toml", ".gitleaks.toml"}

// configsPattern is a glob that matches both configs. Dagger's include patterns
// do not expand braces, so a pattern naming exactly the two would match
// neither; this one may match other files, which configOf never reads.
const configsPattern = ".*leaks.toml"

// findingsExitCode is the status betterleaks exits with when it finds a
// secret, as its --exit-code sets it: 0 is clean, and any other status is a
// failure to run, as 1 is when its configuration does not load or its scan does not
// finish, and 2 when it panics. Its documentation gives the flag as the exit code when leaks have
// been encountered.
const findingsExitCode = 3

// BetterleaksValidate checks the workspace, the commits a change adds, and its whole
// history, for secrets with betterleaks.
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

	return scan(ctx, source{Directory: src, nonce: nonce}, filesArgs, outcome.KindFile, examined)
}

// filesArgs are what a scan of files runs betterleaks with besides flags.
var filesArgs = []string{"filesystem", "."}

// flags are what each scan runs betterleaks with: its report as JSON on stdout,
// each secret redacted, and its findings status. A secret sent to its provider to
// validate it leaves the machine, so no environment variable may turn that on.
var flags = []string{
	"--no-banner", "--no-color", "--redact", "--output=-",
	"--validate=false", "--analyze=false",
	"--exit-code=" + strconv.Itoa(findingsExitCode),
}

// gitFlags are what each scan of commits runs betterleaks with besides: a merge's own
// changes are scanned too, which a merge that resolves a conflict adds, and no file is
// too large to scan but one past the most betterleaks takes, 4 GiB.
var gitFlags = []string{"--include=merges", "--git-max-blob-mib=4096"}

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

	commits, err := headRevision(ctx, repo.Head().TargetCommit())
	if err != nil {
		return unscanned(ctx, err)
	}

	src := files.Source(ws).WithDirectory(".git", repo.Directory())

	return scan(ctx, source{Directory: src, nonce: nonce},
		slices.Concat([]string{gitCommand}, gitFlags, []string{revisionFlag + commits, "."}),
		outcome.KindGitCommits, []string{"git:" + commits})
}

// historyFiles is what History reads: every commit HEAD holds, and the workspace's
// configuration.
var historyFiles = commitsFiles

// History fails when betterleaks finds a secret in any commit of HEAD's history.
//
// Commits scans a commit once, by the rules of its day. A rule added to the
// configuration, or brought by a later betterleaks, may find a secret in a commit
// that passed, and one a later commit removed is in no file for Secrets to find. So
// History scans every commit again, by the rules there are now.
//
// A commit can't be changed once others build on it. Revoke the secret it holds,
// then let that finding pass in the configuration's filter, by its rule, commit and
// file, where a comment says why.
//
// A shallow clone holds only some of the commits, so it could not run in one.
// +check
func (*BetterleaksValidate) History(ctx context.Context, ws *dagger.Workspace) error {
	run := historyRun(ctx, ws, historyFiles, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// HistoryReport returns the SARIF 2.1.0 log of the run History judges, however
// it ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: HEAD, given, since
// betterleaks does not say what it read, and how many commits it holds, as the
// run's commits property.
func (*BetterleaksValidate) HistoryReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. betterleaks runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := historyRun(ctx, ws, historyFiles, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("history.sarif", log), nil
}

// gitCommand is Git, and the subcommand with which betterleaks scans commits.
const gitCommand = "git"

// commitsProperty is the property of a run that holds how many commits it scanned.
const commitsProperty = "commits"

// shallowFile is the file of a Git directory that lists the commits a shallow clone
// ends at.
const shallowFile = "shallow"

// historyRun returns the receipt of a scan of every commit of HEAD's history, which
// reads what files declares, however it ended, given nonce when the caller made one.
func historyRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files, nonce string,
) *sarif.Run {
	repo := files.Git(ws)
	git := repo.Directory()

	shallow, err := git.Exists(ctx, shallowFile)
	if err != nil {
		return unscanned(ctx, fmt.Errorf("find whether the clone is shallow: %w", err))
	}

	if shallow {
		return unscanned(ctx, errors.New("the clone is shallow, so commits are missing: "+
			"fetch the whole history, as git fetch --unshallow does"))
	}

	head, err := repo.Head().TargetCommit().SHA(ctx)
	if err != nil {
		return unscanned(ctx, fmt.Errorf("read HEAD: %w", err))
	}

	src := files.Source(ws).WithDirectory(".git", git)

	count, err := commitCount(ctx, src, head)
	if err != nil {
		return unscanned(ctx, err)
	}

	run := scan(ctx, source{Directory: src, nonce: nonce},
		slices.Concat([]string{gitCommand}, gitFlags, []string{revisionFlag + head, "."}),
		outcome.KindGitCommits, []string{"git:" + head})
	outcome.Property(run, commitsProperty, count)

	return run
}

// commitCount returns how many commits head's history holds in src, as Git counts
// them.
func commitCount(ctx context.Context, src *core.Directory, head string) (int, error) {
	out, err := betterleaks.New(betterleaks.BetterleaksOpts{Source: src}).Ctr().
		WithExec([]string{gitCommand, "rev-list", "--count", head}).Stdout(ctx)
	if err != nil {
		return 0, fmt.Errorf("count the commits: %w", err)
	}

	count, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("count the commits: %w", err)
	}

	return count, nil
}

// unscanned returns the receipt of a scan that could not start, with err as why.
func unscanned(ctx context.Context, err error) *sarif.Run {
	version, pinErr := betterleaks.New().Pinned(ctx)
	run := outcome.NewRun("betterleaks", version)
	outcome.Failed(run, declaration.Explain(errors.Join(err, pinErr)))

	return run
}

// source is what a scan reads, the nonce it is given when its caller made one, and the
// environment a control has it run in.
type source struct {
	*core.Directory

	nonce       string
	environment map[string]string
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
// findingsExitCode is the findings of its report, and any other status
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

	ctr := declaration.WithNonce(l.Ctr(), src.nonce)
	for _, name := range slices.Sorted(maps.Keys(src.environment)) {
		ctr = ctr.WithEnvVariable(name, src.environment[name])
	}

	ran := ctr.WithExec(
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
// none when it has neither. betterleaks looks for neither itself, so the flag names
// it.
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

// revisionFlag states the commits betterleaks scans, as Git names a revision or a range.
const revisionFlag = "--revision="

// headRevision returns the range of the commits commit adds.
func headRevision(ctx context.Context, commit *core.GitCommit) (string, error) {
	sha, err := commit.SHA(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD: %w", err)
	}

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's parents: %w", err)
	}

	return revision(sha, parents), nil
}

// revision returns what names the commits head, whose parents are parents, adds: those
// reachable from head but not from its first parent, or head, the only commit there is
// when it has none.
func revision(head string, parents []string) string {
	if len(parents) == 0 {
		return head
	}

	return parents[0] + ".." + head
}
