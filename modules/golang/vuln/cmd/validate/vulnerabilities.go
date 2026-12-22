// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"

	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// reachedLevel is the level govulncheck gives, at its default symbol scan, a
// vulnerability whose symbol the code calls. One it only imports or requires
// is a warning or a note. Keeping only these is govulncheck's own default
// verdict, not a rule of this check's: in its text mode it fails only on a
// called symbol.
const reachedLevel = "error"

// unreachedID names the notification that lists what govulncheck reported
// but the code does not reach.
const unreachedID = "vulnerabilities-unreached"

// scan runs govulncheck on the module and fills run with what it
// examined, the module's packages, and what it found, the vulnerabilities its
// own SARIF says the code reaches, and returns why it could not run, if it
// could not.
func (*GoModule) scan(
	ctx context.Context, scanner *govulncheck.Govulncheck, run *sarif.Run,
) error {
	// govulncheck runs in the Go toolchain's container, with the source
	// mounted and the module as its working directory, so go list there names
	// the packages govulncheck loads.
	listed, err := scanner.Ctr().WithExec([]string{"go", "list", "-json", "./..."}).Stdout(ctx)
	if err != nil {
		return fmt.Errorf("list the module's packages: %w", err)
	}

	packages, err := golist.OwnPackages(listed)
	if err != nil {
		return err
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts:
	// a run the network cut short would be replayed to a retry.
	report, err := scanner.Ctr().WithExec([]string{"-format", "sarif", "./..."},
		core.ContainerWithExecOpts{UseEntrypoint: true}).Stdout(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, stderr = exited.ExitCode, exited.Stderr
	} else if err != nil {
		return err
	}

	paths := make([]string, len(packages))
	for i, p := range packages {
		paths[i] = p.ImportPath
	}

	return judge(run, code, report, stderr, paths)
}

// judge fills run from one govulncheck run, which exited with code, wrote
// report, its SARIF, and printed stderr, over packages, and returns why it
// could not run, if it could not. With -format sarif govulncheck exits 0
// whatever it finds, so any other status could not run, as does a report that
// does not read as one SARIF run. What it found is each result at
// reachedLevel: a vulnerability the code only imports or requires is not one,
// and a note on the invocation names each such vulnerability, so the receipt
// says what was left out and why.
func judge(run *sarif.Run, code int, report, stderr string, packages []string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	for _, p := range packages {
		run.AddDistinctArtifact(p)
	}

	if code != 0 {
		return fmt.Errorf("govulncheck exited %d: %s", code, stderr)
	}

	read, err := sarif.FromString(report)
	if err != nil {
		return fmt.Errorf("read govulncheck's SARIF: %w", err)
	}

	if len(read.Runs) != 1 {
		return fmt.Errorf("govulncheck's SARIF holds %d runs, not one", len(read.Runs))
	}

	run.Results = []*sarif.Result{}

	var unreached []string

	for _, r := range read.Runs[0].Results {
		switch {
		case r.Level == reachedLevel:
			run.Results = append(run.Results, r)
		case r.RuleID != nil:
			unreached = append(unreached, *r.RuleID)
		default:
			unreached = append(unreached, "an unnamed vulnerability")
		}
	}

	if len(unreached) > 0 {
		invocation.AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID(unreachedID)).
			WithMessage(sarif.NewTextMessage(fmt.Sprintf(
				"%d imported or required only, unreached: %s",
				len(unreached), strings.Join(unreached, ", ")))))
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}
