// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	pathpkg "path"
	"slices"
	"strconv"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
)

// mount is where the Go module mounts the source.
const mount = "/mnt"

// denial is one import a rule denies, at its file, relative to the workspace
// root, line and column.
type denial struct {
	file         string
	line, column int
	message      string
}

// diagnostic is one diagnostic of the analysis checker's -json output, at
// posn, file:line:column.
type diagnostic struct {
	Posn    string `json:"posn"`
	Message string `json:"message"`
}

// parseDenials reads importvet's -json output from module t: by package, then
// analyzer, either the analyzer's diagnostics or the error it failed with. A
// package analyzed with its tests appears twice, so a denial is kept once.
func parseDenials(t gomodule.GoModule, out string) ([]denial, error) {
	var tree map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &tree); err != nil {
		return nil, fmt.Errorf("parse importvet output: %w", err)
	}

	var found []denial

	for pkg, analyzers := range tree {
		for _, raw := range analyzers {
			var failed struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(raw, &failed) == nil && failed.Error != "" {
				return nil, fmt.Errorf("%s: %s", pkg, failed.Error)
			}

			var diagnostics []diagnostic
			if err := json.Unmarshal(raw, &diagnostics); err != nil {
				return nil, fmt.Errorf("parse importvet diagnostics of %s: %w", pkg, err)
			}

			for _, d := range diagnostics {
				f, err := denialAt(t, d)
				if err != nil {
					return nil, err
				}

				if !slices.Contains(found, f) {
					found = append(found, f)
				}
			}
		}
	}

	return found, nil
}

// denialAt returns d as a denial in module t, with its file, and any path its
// message names, relative to the workspace root: the checker names a file
// absolute, and importvet the rule file that denies the import.
func denialAt(t gomodule.GoModule, d diagnostic) (denial, error) {
	file, column, ok := strings.CutLast(d.Posn, ":")
	if ok {
		var line string
		if file, line, ok = strings.CutLast(file, ":"); ok {
			l, lineErr := strconv.Atoi(line)
			c, columnErr := strconv.Atoi(column)

			if lineErr == nil && columnErr == nil {
				return denial{
					file: workspaceFile(t, file), line: l, column: c,
					message: strings.ReplaceAll(d.Message, mount+"/", ""),
				}, nil
			}
		}
	}

	return denial{}, fmt.Errorf("parse importvet position %q", d.Posn)
}

// workspaceFile returns file, as importvet named it in module t, relative to
// the workspace root.
func workspaceFile(t gomodule.GoModule, file string) string {
	if pathpkg.IsAbs(file) {
		return strings.TrimPrefix(file, mount+"/")
	}

	return pathpkg.Join(t.Path, file)
}

// judge records on run what Imports examined, the rule files and the modules
// importvet ran in, and what it found: each import a rule denies, in order,
// and each rule file that governs nothing.
func judge(run *sarif.Run, examined []string, denied []denial, ungoverned []string) {
	run.Results = []*sarif.Result{}

	for _, e := range examined {
		run.AddDistinctArtifact(e)
	}

	slices.SortFunc(denied, func(a, b denial) int {
		return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line),
			cmp.Compare(a.column, b.column), strings.Compare(a.message, b.message))
	})

	for _, d := range denied {
		run.Results = append(run.Results, sarif.NewRuleResult("denied-import").
			WithMessage(sarif.NewTextMessage(d.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(d.file)).
					WithRegion(sarif.NewRegion().WithStartLine(d.line).WithStartColumn(d.column)))}))
	}

	for _, c := range ungoverned {
		run.Results = append(run.Results, sarif.NewRuleResult("rule-file-governs-nothing").
			WithMessage(sarif.NewTextMessage("in no Go module, so it governs nothing")).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(c)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}
