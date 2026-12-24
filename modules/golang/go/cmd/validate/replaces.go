// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"golang.org/x/mod/modfile"

	"dagger/go-validate/internal/dagger"
)

// replacesFiles is what Replaces reads: each go.mod, and .gitattributes, which
// says which are generated.
var replacesFiles = declaration.Files{Inputs: []string{module.GoMods, declaration.AttributesFiles}}

// Replaces fails when a replace directive in any go.mod has no reason.
//
// A replace pins a dependency against what its requirers ask for, so its
// reason belongs beside it: a comment on the line, above it, or above the
// replace block it sits in. The Dagger SDK's generated modules are left out.
// Its receipt examines each hand-written go.mod, and finds each replace with
// no reason, at its line.
// +check
func (*GoValidate) Replaces(ctx context.Context, ws *dagger.Workspace) error {
	run := replacesRun(ctx, ws, replacesFiles)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// ReplacesReport returns the SARIF 2.1.0 log of the run Replaces judges,
// however it ended: clean, with findings, or could not run, which only its
// invocation's executionSuccessful tells apart. A check that passes returns
// nothing, so this is where a caller reads what a clean one examined: each
// hand-written go.mod.
func (*GoValidate) ReplacesReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. The check runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := replacesRun(ctx, ws, replacesFiles)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("replaces.sarif", log), nil
}

// replacesRun returns the receipt of Replaces, which reads what files declares,
// however it ended.
func replacesRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files,
) *sarif.Run {
	src := files.Source(ws)

	return receipt(ctx, "go-validate replaces", func(run *sarif.Run) error {
		files, err := attributesdirectory.Authored(ctx, src, module.GoMods)
		if err != nil {
			return err
		}

		var (
			judged []string
			found  []finding
		)

		for _, file := range files {
			contents, err := src.File(file).Contents(ctx)
			if err != nil {
				return fmt.Errorf("read %s: %w", file, err)
			}

			unexplained, err := unexplainedReplaces(file, []byte(contents))
			if err != nil {
				return err
			}

			judged = append(judged, file)
			found = append(found, unexplained...)
		}

		outcome.Reported(run, outcome.KindFile, judged...)
		judge(run, "replace-gives-no-reason", found)

		return nil
	})
}

// unexplainedReplaces returns the replace directives of go.mod file, whose
// contents are data, with no comment on their line, above them, or above their
// block, each at its line.
func unexplainedReplaces(file string, data []byte) ([]finding, error) {
	f, err := modfile.Parse(file, data, nil)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	var out []finding

	unexplained := func(path string, line int) finding {
		return finding{
			file: file, line: line, message: "replace " + path + " has no comment giving its reason",
		}
	}

	for _, stmt := range f.Syntax.Stmt {
		switch s := stmt.(type) {
		case *modfile.Line:
			if len(s.Token) > 1 && s.Token[0] == "replace" && !commented(s.Comments) {
				out = append(out, unexplained(s.Token[1], s.Start.Line))
			}
		case *modfile.LineBlock:
			if len(s.Token) == 0 || s.Token[0] != "replace" || commented(s.Comments) {
				continue
			}

			for _, l := range s.Line {
				if !commented(l.Comments) && len(l.Token) > 0 {
					out = append(out, unexplained(l.Token[0], l.Start.Line))
				}
			}
		}
	}

	return out, nil
}

// commented reports whether c holds a comment above or after its statement.
func commented(c modfile.Comments) bool {
	for _, comments := range [][]modfile.Comment{c.Before, c.Suffix} {
		for _, comment := range comments {
			if strings.TrimSpace(strings.TrimPrefix(comment.Token, "//")) != "" {
				return true
			}
		}
	}

	return false
}
