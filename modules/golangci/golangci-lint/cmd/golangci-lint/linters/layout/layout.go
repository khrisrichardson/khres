// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package layout is a golangci-lint module plugin that holds library code to
// no literal of the repository it lives in: neither a directory of its layout
// nor its name.
//
// Code that names a directory of the repository it lives in, such as
// "modules/*/*/go.mod" or "docs", reads only that repository right: a
// repository laid out another way gets a wrong answer and no error. The
// repository lists the top-level directories it chose, and any string literal
// whose first path element is one of them is reported. Code that names the
// repository itself, such as a "khres:pins" scheme or a "khres-" image prefix,
// carries one repository's identity into every repository that imports it, so
// given the repository's path, any string literal holding its name as a word
// is reported too, but for the repository's own import paths. Struct tags are
// left alone, since they name fields of a format, not paths. Which files the
// rule covers, library code and not tests, is the repository's configuration
// to say, as is each file still allowed while it waits for the change that
// frees it.
package layout

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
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
	// Repository is the repository's path, the prefix of its Go modules'
	// paths, such as github.com/owner/name. Its last element is the name no
	// literal may hold; with none, names are not checked.
	Repository string `json:"repository"`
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

	c := checker{directories: directories, repository: strings.TrimSuffix(s.Repository, "/")}

	if s.Repository != "" {
		if !strings.Contains(c.repository, "/") {
			return nil, fmt.Errorf(
				"layout repository %q: want a path such as github.com/owner/name", s.Repository)
		}

		name := path.Base(c.repository)
		c.name = regexp.MustCompile(`(^|[^A-Za-z0-9])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9])`)
	}

	return &analysis.Analyzer{
		Name: "layout",
		Doc:  "checks that library code names neither its repository's layout nor its name",
		Run:  c.run,
	}, nil
}

type checker struct {
	directories map[string]bool
	repository  string
	name        *regexp.Regexp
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

		return
	}

	if c.name == nil || value == c.repository || strings.HasPrefix(value, c.repository+"/") {
		return
	}

	if c.name.MatchString(value) {
		pass.Reportf(lit.Pos(), "%s names the repository %s; "+
			"take the name from the caller, or name the concept by its own domain", lit.Value, c.repository)
	}
}
