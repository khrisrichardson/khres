// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package layout is a golangci-lint module plugin that holds library code to
// no literal of the repository's own layout.
//
// Code that names a directory of the repository it lives in, such as
// "modules/*/*/go.mod" or "docs", reads only that repository right: a
// repository laid out another way gets a wrong answer and no error. The
// repository lists the top-level directories it chose, and any string literal
// whose first path element is one of them is reported. Struct tags are left
// alone, since they name fields of a format, not paths. Which files the rule
// covers, library code and not commands or tests, is the repository's
// configuration to say, as is each file still allowed while it waits for the
// change that frees it.
package layout

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

//nolint:gochecknoinits // a golangci-lint module plugin registers itself in init
func init() {
	register.Plugin("layout", New)
}

// Settings configure the analyzer.
type Settings struct {
	// Directories are the top-level directories of the repository's own layout.
	Directories []string `json:"directories"`
}

// plugin is the golangci-lint module plugin.
type plugin struct{ analyzer *analysis.Analyzer }

// New returns the plugin for its settings.
func New(settings any) (register.LinterPlugin, error) {
	s, err := register.DecodeSettings[Settings](settings)
	if err != nil {
		return nil, fmt.Errorf("decode layout settings: %w", err)
	}

	analyzer, err := NewAnalyzer(s)
	if err != nil {
		return nil, err
	}

	return plugin{analyzer: analyzer}, nil
}

// BuildAnalyzers returns the plugin's analyzer.
func (p plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{p.analyzer}, nil
}

// GetLoadMode returns the load mode the analyzer needs: syntax only.
func (plugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

// NewAnalyzer returns an analyzer for settings, refusing a directory that is
// empty or more than one path element.
func NewAnalyzer(s Settings) (*analysis.Analyzer, error) {
	if len(s.Directories) == 0 {
		return nil, errors.New(
			"layout: directories lists none; name the repository's top-level directories")
	}

	directories := map[string]bool{}

	for _, d := range s.Directories {
		if d == "" || strings.Contains(d, "/") {
			return nil, fmt.Errorf("layout directory %q: want one top-level directory name", d)
		}

		directories[d] = true
	}

	return &analysis.Analyzer{
		Name: "layout",
		Doc:  "checks that library code names no directory of the repository's own layout",
		Run:  checker{directories: directories}.run,
	}, nil
}

type checker struct {
	directories map[string]bool
}

func (c checker) run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		tags := map[*ast.BasicLit]bool{}

		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Field:
				if n.Tag != nil {
					tags[n.Tag] = true
				}
			case *ast.BasicLit:
				if n.Kind == token.STRING && !tags[n] {
					c.check(pass, n)
				}
			}

			return true
		})
	}

	return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
}

func (c checker) check(pass *analysis.Pass, lit *ast.BasicLit) {
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return
	}

	first, _, _ := strings.Cut(strings.TrimPrefix(value, "./"), "/")
	if c.directories[first] {
		pass.Reportf(lit.Pos(), "%s names the repository's own %s/ directory; "+
			"take the path from the caller, or find it as a tool reports it", lit.Value, first)
	}
}
