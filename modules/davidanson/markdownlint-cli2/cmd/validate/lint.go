// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/markdownlint-cli2-validate/internal/dagger/clients/markdownlint"
)

const (
	// problemsFound is the status markdownlint-cli2 exits with when it found an
	// error, as https://github.com/DavidAnson/markdownlint-cli2#exit-codes
	// documents: any other but 0 is a run that failed.
	problemsFound = 1
	// warning is the level of a problem of a rule the configuration makes a
	// warning, which markdownlint-cli2 reports without failing.
	warning = "warning"
	// launcherPath is where launcher is mounted.
	launcherPath = "/lint.mjs"
)

// launcher runs markdownlint-cli2 and prints what it finds as a SARIF log.
//
//go:embed lint.mjs
var launcher string

// examine runs markdownlint-cli2 on the hand-written Markdown of source, which
// is lint's, and fills run with those files, which it examined, and each
// problem it found, and returns why it could not run, if it could not.
func examine(
	ctx context.Context, lint *markdownlint.Markdownlint, run *sarif.Run,
	source *core.Directory, nonce string,
) error {
	files, err := attributesdirectory.Authored(ctx, source, "**/*.md")
	if err != nil {
		return err
	}

	if len(files) == 0 {
		// Markdown is what it judges, and a workspace with none gives it
		// nothing to examine, which is no pass: given no path,
		// markdownlint-cli2 would check whatever its configuration names.
		return errors.New("there is no hand-written Markdown to examine")
	}

	ctr := lint.Ctr()

	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return err
	}

	args := append([]string{"node", launcherPath}, entrypoint...)
	for _, f := range files {
		// markdownlint-cli2 reads arguments as globs; a leading : makes one a
		// literal path.
		args = append(args, ":"+f)
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts.
	report, err := declaration.WithNonce(ctr, nonce).
		WithNewFile(launcherPath, launcher).WithExec(args).Stdout(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, report, stderr = exited.ExitCode, exited.Stdout, exited.Stderr
	} else if err != nil {
		return err
	}

	return judge(run, code, report, stderr, files)
}

// judge fills run from one markdownlint-cli2 run, which exited with code,
// printed report, a SARIF log, and stderr, over files, and returns why it could
// not run, if it could not. markdownlint-cli2 exits problemsFound when it
// reports an error, so 0 with none is clean, problemsFound with some is
// findings, and anything else could not run: any other status, a status that
// disagrees with the report, and a report that does not read. A warning alone
// is not a finding, as it is not to markdownlint-cli2.
func judge(run *sarif.Run, code int, report, stderr string, files []string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	outcome.Given(run, outcome.KindFile, files...)

	if code != 0 && code != problemsFound {
		return fmt.Errorf("markdownlint-cli2 exited %d: %s", code, strings.TrimSpace(stderr))
	}

	results, err := outcome.Results(report)
	if err != nil {
		return fmt.Errorf("markdownlint-cli2: %w: %s", err, strings.TrimSpace(stderr))
	}

	found := slices.DeleteFunc(results, func(r *sarif.Result) bool {
		return r.Level == warning
	})

	switch {
	case code == problemsFound && len(found) == 0:
		return fmt.Errorf("markdownlint-cli2 exited %d with no error", code)
	case code == 0 && len(found) > 0:
		return fmt.Errorf("markdownlint-cli2 exited 0 with %d errors", len(found))
	}

	run.Results = found

	invocation.WithExecutionSuccessful(true)

	return nil
}
