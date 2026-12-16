// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package stability measures how stable each package of a repository is, and
// reports a package that depends on a less stable one, after Robert Martin's
// Stable Dependencies and Stable Abstractions principles.
//
// A package's instability is its efferent couplings (the repository's packages
// it imports) over its total couplings (those plus the repository's packages
// that import it): 0 is depended on and depends on nothing, 1 the reverse. Its
// abstractness is the share of its named types that are interfaces. Its
// distance from the main sequence, |abstractness + instability - 1|, is 0 for
// a package as abstract as it is stable, and grows for one that is concrete
// and depended on, or abstract and depended on by nothing.
//
// Only the repository's own packages count: a dependency outside it is
// neither an efferent coupling nor measured.
package stability

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strings"
)

// Package is what the measures need of one package.
type Package struct {
	// Path is the package's import path.
	Path string
	// Imports are the import paths it imports.
	Imports []string
	// Interfaces and Types count its named interface types and all its named types.
	Interfaces, Types int
}

// Measure is one package's measures.
type Measure struct {
	Path         string  `json:"path"`
	Afferent     int     `json:"afferent"`
	Efferent     int     `json:"efferent"`
	Instability  float64 `json:"instability"`
	Abstractness float64 `json:"abstractness"`
	Distance     float64 `json:"distance"`
}

// Violation is a package that depends on a less stable one.
type Violation struct {
	Path        string  `json:"path"`
	Instability float64 `json:"instability"`
	DependsOn   string  `json:"dependsOn"`
	// DependencyInstability is the instability of DependsOn, greater than Instability.
	DependencyInstability float64 `json:"dependencyInstability"`
}

// Report is the measures of every package, by import path, and the violations.
type Report struct {
	Packages   []Measure   `json:"packages"`
	Violations []Violation `json:"violations"`
}

// Analyze measures packages, counting as couplings only imports among them.
func Analyze(packages []Package) Report {
	own := map[string]bool{}
	for _, p := range packages {
		own[p.Path] = true
	}

	efferent := map[string][]string{}
	afferent := map[string]int{}

	for _, p := range packages {
		for _, imp := range unique(p.Imports) {
			if own[imp] && imp != p.Path {
				efferent[p.Path] = append(efferent[p.Path], imp)
				afferent[imp]++
			}
		}
	}

	instability := map[string]float64{}
	report := Report{Packages: []Measure{}, Violations: []Violation{}}

	for _, p := range packages {
		ce, ca := len(efferent[p.Path]), afferent[p.Path]

		i := 0.0
		if ce+ca > 0 {
			i = float64(ce) / float64(ce+ca)
		}

		a := 0.0
		if p.Types > 0 {
			a = float64(p.Interfaces) / float64(p.Types)
		}

		instability[p.Path] = i
		report.Packages = append(report.Packages, Measure{
			Path: p.Path, Afferent: ca, Efferent: ce,
			Instability: round(i), Abstractness: round(a), Distance: round(math.Abs(a + i - 1)),
		})
	}

	for _, p := range packages {
		for _, dep := range efferent[p.Path] {
			if instability[dep] > instability[p.Path] {
				report.Violations = append(report.Violations, Violation{
					Path: p.Path, Instability: round(instability[p.Path]),
					DependsOn: dep, DependencyInstability: round(instability[dep]),
				})
			}
		}
	}

	slices.SortFunc(report.Packages, func(x, y Measure) int { return strings.Compare(x.Path, y.Path) })
	slices.SortFunc(report.Violations, func(x, y Violation) int {
		if c := strings.Compare(x.Path, y.Path); c != 0 {
			return c
		}

		return strings.Compare(x.DependsOn, y.DependsOn)
	})

	return report
}

// JSON returns the report as indented JSON.
func (r Report) JSON() ([]byte, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode stability report: %w", err)
	}

	return append(b, '\n'), nil
}

// listed is what Load reads of each package go list -json prints.
type listed struct {
	ImportPath string   `json:"ImportPath"`
	Dir        string   `json:"Dir"`
	GoFiles    []string `json:"GoFiles"`
	Imports    []string `json:"Imports"`
}

// Load reads go list -json output, one JSON object per package, and counts
// each package's named types by parsing its Go files, which it opens through
// open, by the path go list gives (its Dir joined with the file name).
func Load(listJSON io.Reader, open func(name string) (io.ReadCloser, error)) ([]Package, error) {
	dec := json.NewDecoder(listJSON)

	var packages []Package

	for {
		var l listed

		err := dec.Decode(&l)
		if errors.Is(err, io.EOF) {
			return packages, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read go list -json: %w", err)
		}

		p := Package{Path: l.ImportPath, Imports: l.Imports}

		for _, name := range l.GoFiles {
			interfaces, types, err := countTypes(filepath.Join(l.Dir, name), open)
			if err != nil {
				return nil, err
			}

			p.Interfaces += interfaces
			p.Types += types
		}

		packages = append(packages, p)
	}
}

// countTypes returns how many named interface types, and how many named types,
// the Go file at name declares.
func countTypes(
	name string, open func(string) (io.ReadCloser, error),
) (interfaces, types int, err error) {
	f, err := open(name)
	if err != nil {
		return 0, 0, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()

	src, err := io.ReadAll(f)
	if err != nil {
		return 0, 0, fmt.Errorf("read %s: %w", name, err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		return 0, 0, fmt.Errorf("parse %s: %w", name, err)
	}

	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}

		for _, spec := range gen.Specs {
			types++

			if ts, ok := spec.(*ast.TypeSpec); ok && isInterface(ts) {
				interfaces++
			}
		}
	}

	return interfaces, types, nil
}

func isInterface(ts *ast.TypeSpec) bool {
	_, ok := ts.Type.(*ast.InterfaceType)

	return ok
}

func unique(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)

	return slices.Compact(s)
}

// precision keeps three decimals, so the report is stable across platforms.
const precision = 1000

func round(f float64) float64 {
	return math.Round(f*precision) / precision
}
