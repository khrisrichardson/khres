// Package main is a Dagger module that analyzes the workspace's GitHub
// workflows and actions with CodeQL, as the codeql workflow does.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/discover"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/codeql-action-validate/internal/dagger"
	"dagger/codeql-action-validate/internal/dagger/clients/codeql"
)

// CodeqlActionValidate analyzes the workspace with CodeQL.
type CodeqlActionValidate struct{}

// actionsFiles is what Actions reads: the workflows and the local actions,
// all of which CodeQL's Actions extractor reads from .github. The codeql
// workflow runs the same queries in CI, and uploads what they find to code
// scanning, so the check is Covered: CI runs no job of its own for it.
var actionsFiles = workspace.Files{Reads: []string{".github/**"}, Covered: true}

const (
	// database is where Actions creates the CodeQL database.
	database = "/tmp/codeql-db"
	// results is where Actions writes what the queries find, as SARIF.
	results = "/tmp/codeql.sarif"
	// actionsSuite is the suite of Actions queries the codeql workflow runs:
	// codeql-action runs a language's code-scanning suite by default.
	actionsSuite = "codeql/actions-queries:codeql-suites/actions-code-scanning.qls"
)

// Actions fails when CodeQL finds a flaw in a workflow or a local action.
//
// It finds what code scanning would report on the pull request: it runs the
// queries the codeql workflow runs, the default code-scanning suite, with the
// bundle the pin follows, the newest codeql-bundle release, which the
// codeql-action the workflow pins adopts the same week.
// +check
func (*CodeqlActionValidate) Actions(ctx context.Context, ws *dagger.Workspace) error {
	src, err := discover.Resolved(ctx, ws, actionsFiles)
	if err != nil {
		return err
	}
	sarif, err := codeql.New(codeql.CodeqlOpts{Source: src}).
		WithExec([]string{
			"database", "create", database, "--language=actions", "--build-mode=none",
			"--source-root=.", "--threads=0",
		}).
		WithExec([]string{
			"database", "analyze", database, actionsSuite,
			"--format=sarif-latest", "--output=" + results, "--threads=0",
		}).
		Ctr().
		File(results).
		Contents(ctx)
	if err != nil {
		return workspace.Explain(err)
	}
	found, err := findings(sarif)
	if err != nil {
		return err
	}
	if len(found) > 0 {
		return fmt.Errorf("CodeQL found %d flaws:\n%s", len(found), strings.Join(found, "\n"))
	}
	return nil
}

// log is the part of a SARIF log that findings reads.
type log struct {
	Runs []struct {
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

// findings returns each result of a SARIF log as its file and line, its rule
// and its message on one line, in the order the log lists them.
func findings(sarif string) ([]string, error) {
	var l log
	if err := json.Unmarshal([]byte(sarif), &l); err != nil {
		return nil, fmt.Errorf("read CodeQL's results: %w", err)
	}
	if len(l.Runs) == 0 {
		return nil, errors.New("read CodeQL's results: the log has no run")
	}
	var found []string
	for _, run := range l.Runs {
		for _, r := range run.Results {
			where := "?"
			if len(r.Locations) > 0 {
				p := r.Locations[0].PhysicalLocation
				where = fmt.Sprintf("%s:%d", p.ArtifactLocation.URI, p.Region.StartLine)
			}
			// A message names each source on a line of its own; one line per
			// finding keeps them apart.
			message := strings.Join(strings.Fields(r.Message.Text), " ")
			found = append(found, fmt.Sprintf("%s: %s: %s", where, r.RuleID, message))
		}
	}
	return found, nil
}
