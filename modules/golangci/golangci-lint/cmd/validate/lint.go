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

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/pkg/configuration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/golangci-lint-validate/internal/dagger"
	gotool "dagger/golangci-lint-validate/internal/dagger/clients/golang"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// The statuses golangci-lint exits with, as its pkg/exitcodes names them: any
// other is a run that failed.
const (
	// issuesFound is the status of a run that reported an issue.
	issuesFound = 1
	// noGoFiles is the status of a run that found no Go file to analyze.
	noGoFiles = 5
)

// sarifReport is where golangci-lint writes its report, outside the source,
// so that nothing else it prints mixes into it.
const sarifReport = "/tmp/golangci-lint.sarif"

// examine runs golangci-lint in the module and fills run with what it examined,
// the module's packages, and what it found, golangci-lint's own SARIF
// results, and returns why it could not run, if it could not.
func (m *GoModule) examine(
	ctx context.Context, lint *golangcilint.GolangciLint, run *sarif.Run, nonce string,
) error {
	allowed, err := m.configured(ctx, lint)
	if err != nil {
		return err
	}

	g, ctr := m.toolchain(lint, nonce)

	listed, err := g.List().Stdout(ctx)
	if err != nil {
		return fmt.Errorf("list the module's packages: %w", err)
	}

	packages, err := golist.OwnPackages(listed)
	if err != nil {
		return err
	}

	paths := make([]string, len(packages))
	for i, p := range packages {
		paths[i] = p.ImportPath
	}

	workdir, err := ctr.Workdir(ctx)
	if err != nil {
		return fmt.Errorf("find where golangci-lint runs: %w", err)
	}

	if ctr, err = allowed.on(ctx, ctr); err != nil {
		return err
	}

	// Its paths are otherwise relative to the configuration it finds.
	ran := lint.WithCtr(ctr).Run().
		WithExec([]string{"--output.sarif.path=" + sarifReport, "--path-mode=abs"}).
		Container(golangcilint.GolangciLintCommandContainerOpts{Expect: dagger.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if allowed.ended(err) {
		return judge(run, stopped, "", allowed.String(), paths)
	}

	if err != nil {
		return err
	}

	var report, stderr string
	if code == 0 || code == issuesFound {
		report, err = ran.File(sarifReport).Contents(ctx)
	} else {
		stderr, err = ran.Stderr(ctx)
	}

	if err != nil {
		return err
	}

	if err := judge(run, code, report, allowed.reason(code, stderr), paths); err != nil {
		return err
	}

	relocate(run.Results, sourceRoot(workdir, m.Path))

	return nil
}

// configured returns how long the workspace's configuration lets a run of lint,
// golangci-lint in the module, take. It fails unless the workspace chose what lint
// checks there.
func (m *GoModule) configured(
	ctx context.Context, lint *golangcilint.GolangciLint,
) (limit, error) {
	printed, err := lint.Config().
		Path(golangcilint.GolangciLintConfigPathOpts{JSONFlag: true}).Stdout(ctx)
	if err != nil {
		return limit{}, fmt.Errorf("find the configuration golangci-lint uses: %w", err)
	}

	config, err := configuration.Used(m.Path, printed)
	if err != nil {
		return limit{}, err
	}

	if config == "" {
		return limit{}, configuration.Missing(m.Path)
	}

	contents, err := m.Source.File(config).Contents(ctx)
	if err != nil {
		return limit{}, fmt.Errorf("read %s: %w", config, err)
	}

	if err = configuration.Chosen(config, []byte(contents)); err != nil {
		return limit{}, fmt.Errorf("%s: %w", config, err)
	}

	timeout, err := configuration.Timeout(config, []byte(contents))
	if err != nil {
		return limit{}, fmt.Errorf("%s: %w", config, err)
	}

	return limit{config: config, timeout: timeout}, nil
}

// toolchain returns the Go toolchain in the module, and the container lint runs
// in: the toolchain's, which is given the module's dependencies, so
// golangci-lint downloads none.
func (m *GoModule) toolchain(
	lint *golangcilint.GolangciLint, nonce string,
) (*gotool.Golang, *core.Container) {
	g := gotool.New(gotool.GolangOpts{Source: m.Source}).WithWorkDir(m.Path).
		WithPrivate(gotool.GolangWithPrivateOpts{Patterns: m.Private, Modules: m.PrivateModules}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: m.ModuleProxy, ChecksumDatabase: m.ChecksumDatabase,
		})
	modules := g.Modules()

	return g.WithModules(modules),
		declaration.WithNonce(g.WithCtr(lint.Ctr()).WithModules(modules).Ctr(), nonce)
}

// sourceRoot returns where the workspace is in a container whose working
// directory, workdir, is dir of it.
func sourceRoot(workdir, dir string) string {
	return path.Clean("/" + strings.TrimSuffix(path.Clean(workdir), path.Clean("/"+dir)))
}

// relocate makes the absolute path of each of results below root relative to it.
func relocate(results []*sarif.Result, root string) {
	for _, result := range results {
		for _, location := range result.Locations {
			if location.PhysicalLocation == nil || location.PhysicalLocation.ArtifactLocation == nil {
				continue
			}

			file := location.PhysicalLocation.ArtifactLocation
			if file.URI == nil {
				continue
			}

			if relative, below := strings.CutPrefix(*file.URI, strings.TrimSuffix(root, "/")+"/"); below {
				file.URI = &relative
			}
		}
	}
}

// judge fills run from one golangci-lint run, which exited with code, wrote
// report, its SARIF, and printed stderr, over packages, and returns why it
// could not run, if it could not. golangci-lint exits issuesFound when it
// reports an issue, so 0 with nothing found is clean, issuesFound with
// something found is findings, and anything else could not run: noGoFiles,
// which examined nothing, any other status, issuesFound with nothing found, 0
// with something found, and a report that outcome.Results does not read.
func judge(run *sarif.Run, code int, report, stderr string, packages []string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	outcome.Given(run, outcome.KindGoPackage, packages...)

	switch code {
	case 0, issuesFound:
	case noGoFiles:
		return errors.New("golangci-lint found no Go file to analyze")
	default:
		return fmt.Errorf("golangci-lint exited %d: %s", code, stderr)
	}

	results, err := outcome.Results(report)
	if err != nil {
		return fmt.Errorf("golangci-lint: %w", err)
	}

	switch {
	case code == issuesFound && len(results) == 0:
		return fmt.Errorf("golangci-lint exited %d with no result", code)
	case code == 0 && len(results) > 0:
		return fmt.Errorf("golangci-lint exited 0 with %d results", len(results))
	}

	run.Results = results

	invocation.WithExecutionSuccessful(true)

	return nil
}
