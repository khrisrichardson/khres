// Package main is a Dagger module that analyzes the workspace's GitHub
// workflows and actions, and on demand its Go modules, with CodeQL, as the
// codeql workflow does.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"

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
) *CodeqlActionValidate {
	return &CodeqlActionValidate{Private: private, PrivateModules: privateModules}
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
// It finds what code scanning would report on the pull request: it runs the
// queries the codeql workflow runs, the security-extended suite, with the
// bundle the pin follows, the newest codeql-bundle release, which the
// codeql-action the workflow pins adopts the same week.
//
// It is not a check: the codeql workflow runs the same queries in CI on each
// pull request, so a check would run them twice. Call it to see before a push
// what that scan will report.
func (*CodeqlActionValidate) Actions(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, actionsFiles)
	if err != nil {
		return err
	}

	return analyze(ctx, codeql.New(codeql.CodeqlOpts{Source: src}), ".", actionsSuite,
		"--language=actions", "--build-mode=none")
}

// goFiles is what Go reads: the workspace's Go packages, with their modules and
// the files they embed.
var goFiles = declaration.Files{Inputs: gomodule.PackageFiles}

// Go fails when CodeQL finds a flaw in the workspace's Go code.
//
// It fails too when CodeQL could load only part of that code, such as where a module
// it requires can't be fetched.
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
		Ctr().
		WithDirectory(codeqlHome, bundle).
		WithEntrypoint([]string{codeqlHome + "/codeql"}).
		WithMountedDirectory(mount, src).
		WithWorkdir(mount)

	return analyze(ctx, ql.WithCtr(ctr), ".", goSuite, "--language=go", "--build-mode=autobuild")
}

// analyze creates a CodeQL database of the source below root with the
// extractor options given, runs suite on it, and fails on any result, each
// named by its file in the workspace.
func analyze(
	ctx context.Context, ql *codeql.Codeql, root, suite string, extractor ...string,
) error {
	create := append([]string{
		"database", "create", database, "--source-root=" + root,
		"--threads=0",
	}, extractor...)

	sarif, err := ql.
		WithExec(create).
		WithExec([]string{
			"database", "analyze", database, suite,
			"--format=sarif-latest", "--output=" + results, "--threads=0",
		}).
		Ctr().
		File(results).
		Contents(ctx)
	if err != nil {
		return declaration.Explain(err)
	}

	found, err := findings(sarif, root)
	if len(found) > 0 {
		err = errors.Join(err,
			fmt.Errorf("CodeQL found %d flaws:\n%s", len(found), strings.Join(found, "\n")))
	}

	return err
}

// log is the part of a SARIF log that findings reads.
type log struct {
	Runs []struct {
		Invocations []struct {
			ToolExecutionNotifications []struct {
				Level   string `json:"level"`
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
			} `json:"toolExecutionNotifications"`
		} `json:"invocations"`
		Results []struct {
			RuleID  string `json:"ruleId"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
					Region struct {
						StartLine int `json:"startLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
	} `json:"runs"`
}

// errPart is why a run that analyzed only part of the code could not run.
var errPart = errors.New("could not run: CodeQL analyzed only part of the code")

// findings returns each result of a SARIF log as its file below root and line,
// its rule and its message on one line, in the order the log lists them. With them
// it returns errPart when CodeQL left code out, as where it could not load a package:
// it exits 0 then, and says so only in a notification of the log, at the level error.
func findings(sarif, root string) ([]string, error) {
	var l log
	if err := json.Unmarshal([]byte(sarif), &l); err != nil {
		return nil, fmt.Errorf("read CodeQL's results: %w", err)
	}

	if len(l.Runs) == 0 {
		return nil, errors.New("read CodeQL's results: the log has no run")
	}

	var found, left []string

	for _, run := range l.Runs {
		for _, i := range run.Invocations {
			for _, n := range i.ToolExecutionNotifications {
				if n.Level == "error" {
					left = append(left, strings.Join(strings.Fields(n.Message.Text), " "))
				}
			}
		}

		for _, r := range run.Results {
			where := "?"

			if len(r.Locations) > 0 {
				p := r.Locations[0].PhysicalLocation
				where = fmt.Sprintf("%s:%d", path.Join(root, p.ArtifactLocation.URI), p.Region.StartLine)
			}
			// A message names each source on a line of its own; one line per
			// finding keeps them apart.
			message := strings.Join(strings.Fields(r.Message.Text), " ")
			found = append(found, fmt.Sprintf("%s: %s: %s", where, r.RuleID, message))
		}
	}

	if len(left) > 0 {
		slices.Sort(left)

		return found, fmt.Errorf("%w:\n%s", errPart, strings.Join(slices.Compact(left), "\n"))
	}

	return found, nil
}
