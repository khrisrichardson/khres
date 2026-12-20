// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"golang.org/x/mod/modfile"

	"dagger/go-validate/internal/dagger"
)

// replacesFiles is what Replaces reads: each go.mod, and .gitattributes, which
// says which are generated.
var replacesFiles = declaration.Files{Inputs: []string{module.GoMods, declaration.Attributes}}

// Replaces fails when a replace directive in any go.mod has no reason.
//
// A replace pins a dependency against what its requirers ask for, so its
// reason belongs beside it: a comment on the line, above it, or above the
// replace block it sits in. The Dagger SDK's generated modules are left out.
// +check
func (*GoValidate) Replaces(ctx context.Context, ws *dagger.Workspace) error {
	src := replacesFiles.Source(ws)

	files, err := attributesdirectory.Authored(ctx, src, module.GoMods)
	if err != nil {
		return err
	}

	var errs []error

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		unexplained, err := unexplainedReplaces(file, []byte(contents))
		if err != nil {
			return err
		}

		for _, r := range unexplained {
			errs = append(errs, fmt.Errorf("%s:%d: replace %s has no comment giving its reason",
				file, r.line, r.path))
		}
	}

	return errors.Join(errs...)
}

// replaceLine is a replace directive: the module it replaces and its line.
type replaceLine struct {
	path string
	line int
}

// unexplainedReplaces returns the replace directives of go.mod contents data
// with no comment on their line, above them, or above their block.
func unexplainedReplaces(file string, data []byte) ([]replaceLine, error) {
	f, err := modfile.Parse(file, data, nil)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	var out []replaceLine

	for _, stmt := range f.Syntax.Stmt {
		switch s := stmt.(type) {
		case *modfile.Line:
			if len(s.Token) > 1 && s.Token[0] == "replace" && !commented(s.Comments) {
				out = append(out, replaceLine{s.Token[1], s.Start.Line})
			}
		case *modfile.LineBlock:
			if len(s.Token) == 0 || s.Token[0] != "replace" || commented(s.Comments) {
				continue
			}

			for _, l := range s.Line {
				if !commented(l.Comments) && len(l.Token) > 0 {
					out = append(out, replaceLine{l.Token[0], l.Start.Line})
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
