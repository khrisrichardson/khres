// Package main is a Dagger module that analyzes the workspace's GitHub
// workflows and actions, and on demand its Go modules, with CodeQL, as the
// codeql workflow does.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/codeql-action-validate/internal/dagger"
	"dagger/codeql-action-validate/internal/dagger/clients/codeql"
	gotool "dagger/codeql-action-validate/internal/dagger/clients/golang"
)

// CodeqlActionValidate analyzes the workspace with CodeQL.
type CodeqlActionValidate struct {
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
) *CodeqlActionValidate {
	return &CodeqlActionValidate{
		Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// actionsFiles is what Actions reads: the workflows and the local actions,
// all of which CodeQL's Actions extractor reads from .github.
var actionsFiles = declaration.Files{Inputs: []string{".github/**"}}

const (
	// database is where Actions creates the CodeQL database.
	database = "/tmp/codeql-db"
	// results is where Actions writes what the queries find, as SARIF.
	results = "/tmp/codeql.sarif"
	// actionsSuite is the suite of Actions queries the codeql workflow runs,
	// security-extended: the default code-scanning suite, with the security
	// queries of lower precision or severity.
	actionsSuite = "codeql/actions-queries:codeql-suites/actions-security-extended.qls"
	// goSuite is the suite of Go queries the codeql workflow runs,
	// security-extended.
	goSuite = "codeql/go-queries:codeql-suites/go-security-extended.qls"
	// codeqlHome is where Go installs the Go bundle in the Go toolchain's
	// container, with the CLI in it, and mount where it mounts the workspace.
	codeqlHome = "/opt/codeql"
	mount      = "/mnt"
)

// Actions fails when CodeQL finds a flaw in a workflow or a local action.
//
// It could not run when there is none. Its receipt examines each file that CodeQL says it
// read, and holds what CodeQL found in them. CodeQL reads what it can of a workflow that
// is not valid YAML and says nothing of the rest, so a pass doesn't cover that.
//
// It finds what code scanning would report on the pull request: it runs the
// queries the codeql workflow runs, the security-extended suite, with the
// bundle the pin follows, the newest codeql-bundle release, which the
// codeql-action the workflow pins adopts the same week.
//
// It is not a check: the codeql workflow runs the same queries in CI on each
// pull request, so a check would run them twice. Call it to see before a push
// what that scan will report.
func (*CodeqlActionValidate) Actions(ctx context.Context, ws *dagger.Workspace) error {
	return scan(ctx, "actions", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, actionsFiles)
		if err != nil {
			return err
		}

		return analyze(ctx, run, codeql.New(codeql.CodeqlOpts{Source: src}), actionsSuite,
			"--language=actions", "--build-mode=none")
	})
}

// goFiles is what Go reads: the workspace's Go packages, with their modules and
// the files they embed.
var goFiles = declaration.Files{Inputs: gomodule.PackageFiles}

// Go fails when CodeQL finds a flaw in the workspace's Go code.
//
// It could not run when CodeQL could load only part of that code, such as where a module
// it requires can't be fetched. Its receipt examines each file that CodeQL says it read,
// and holds what CodeQL found in them.
//
// It runs the queries the codeql workflow runs on Go, the security-extended
// suite, with the Go bundle pinned beside the Actions one, and
// builds every Go module with the workspace's Go toolchain. Like the workflow,
// it makes one database of every module, so a flow is followed across the
// modules a module replaces, and each package is extracted once.
//
// It is not a check: one database of every module takes longer than the rest
// of dagger check together, on a change to any Go code, and the codeql
// workflow runs the same queries on each pull request. Call it to see before a
// push what that scan will report.
func (v *CodeqlActionValidate) Go(ctx context.Context, ws *dagger.Workspace) error {
	return scan(ctx, "go", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, goFiles)
		if err != nil {
			return err
		}

		ql := codeql.New()
		bundle := ql.Bundle("go")
		ctr := gotool.New().
			WithPrivate(gotool.GolangWithPrivateOpts{
				Patterns: v.Private, Modules: v.PrivateModules,
			}).
			WithModuleProxy(gotool.GolangWithModuleProxyOpts{
				Proxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
			}).
			Ctr().
			WithDirectory(codeqlHome, bundle).
			WithEntrypoint([]string{codeqlHome + "/codeql"}).
			WithMountedDirectory(mount, src).
			WithWorkdir(mount)

		return analyze(ctx, run, ql.WithCtr(ctr), goSuite,
			"--language=go", "--build-mode=autobuild")
	})
}

// scan keeps the receipt of a scan of language with CodeQL, which analyze fills, and
// returns its error.
func scan(ctx context.Context, language string, analyze func(*sarif.Run) error) error {
	version, err := codeql.New().Pinned(ctx, codeql.CodeqlPinnedOpts{Language: language})
	run := outcome.NewRun("CodeQL", strings.TrimPrefix(version, "codeql-bundle-"))

	if err == nil {
		err = analyze(run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// analyze creates a CodeQL database of the source in ql's working directory with the
// extractor options given, runs suite on it, and fills run with what it says.
func analyze(
	ctx context.Context, run *sarif.Run, ql *codeql.Codeql, suite string, extractor ...string,
) error {
	create := append([]string{
		"database", "create", database, "--source-root=.", "--threads=0",
	}, extractor...)

	log, err := ql.
		WithExec(create).
		WithExec([]string{
			"database", "analyze", database, suite,
			"--format=sarif-latest", "--output=" + results, "--threads=0",
		}).
		Ctr().
		File(results).
		Contents(ctx)
	if err != nil {
		return err
	}

	return judge(run, log)
}
