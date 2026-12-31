// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package layout finds what this repository's projects lack of their READMEs, in
// any tree.
package layout

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	// Registers functions with the engine's discovery.
	_ "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
	"github.com/khrisrichardson/khres/pkg/project"
)

// Inputs are the files Check reads: the modules dagger.toml records, which say
// which projects run, and what each project holds.
var Inputs = []string{declaration.Config, project.Root + "/**"}

// Check is the check that every project has a README, with the markers of each
// section the project can fill.
var Check = &checks.Check{
	Name:  "validate layout",
	Files: model.Files{Inputs: Inputs},
	Judge: func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		judged, found, err := Lacking(ctx, place.Tree)
		if err != nil {
			return nil, err
		}

		return &checks.Judgment{Kind: outcome.KindDirectory, Examined: judged, Found: found}, nil
	},
}

// functions stands for the directories of the workspace's KRM functions.
const functions = "krm:functions"

// Lacking returns the directory of each project of source, the workspace, and a
// finding for each README a project lacks, at the project, and for each section
// one can fill whose markers its README lacks, at the README.
func Lacking(
	ctx context.Context, source tree.Tree,
) (judged []string, found []checks.Finding, err error) {
	contents, err := source.Glob(ctx, project.Dir("*/*/*"))
	if err != nil {
		return nil, nil, fmt.Errorf("find the projects: %w", err)
	}

	holds, err := holdingsOf(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	judged = project.Dirs(contents)

	for _, dir := range judged {
		lacks, err := holds.findings(ctx, source, dir)
		if err != nil {
			return nil, nil, err
		}

		found = append(found, lacks...)
	}

	return judged, found, nil
}

// holdings are what the projects hold that runs: the names of each one's
// modules, by its directory, and the directory of each with a KRM function.
type holdings struct {
	modules   map[string][]string
	functions map[string]bool
}

// holdingsOf returns what the projects of source hold that runs: the modules
// dagger.toml records, and the KRM functions.
func holdingsOf(ctx context.Context, source tree.Tree) (holdings, error) {
	config, err := source.Contents(ctx, declaration.Config)
	if err != nil {
		return holdings{}, err
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return holdings{}, err
	}

	h := holdings{modules: project.Modules(dirs), functions: map[string]bool{}}

	found, err := discovery.Discover(ctx, source, []string{functions})
	if err != nil {
		return holdings{}, fmt.Errorf("find the KRM functions: %w", err)
	}

	for _, dir := range found[functions] {
		h.functions[path.Clean(tree.Plain(dir))] = true
	}

	return h, nil
}

// findings returns what the project in dir of source lacks: a README, or in it
// the markers of a section the project can fill.
func (h holdings) findings(
	ctx context.Context, source tree.Tree, dir string,
) ([]checks.Finding, error) {
	file := path.Join(dir, "README.md")

	exists, err := source.Exists(ctx, file)
	if err != nil {
		return nil, err
	}

	if !exists {
		return []checks.Finding{{
			URI: dir, Rule: "readme-missing",
			Message: "no README.md; write one saying what the project is for here",
		}}, nil
	}

	readme, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	goFiles, err := source.Glob(ctx, path.Join(tree.Exactly(dir), project.GoFiles))
	if err != nil {
		return nil, fmt.Errorf("find the library of %s: %w", dir, err)
	}

	return missingSections(file, readme, project.Sections(
		len(h.modules[dir]) > 0, h.functions[dir], len(project.Library(dir, goFiles)) > 0,
	)), nil
}

// missingSections returns a finding for each of sections whose BEGIN or END
// marker readme, the contents of file, lacks, at file.
func missingSections(file, readme string, sections []string) []checks.Finding {
	var out []checks.Finding

	for _, s := range sections {
		begin, end := "<!-- BEGIN "+s+" -->", "<!-- END "+s+" -->"
		if !strings.Contains(readme, begin) || !strings.Contains(readme, end) {
			out = append(out, checks.Finding{
				URI: file, Rule: "readme-lacks-section",
				Message: fmt.Sprintf("no %s section; add %s and %s where it goes", s, begin, end),
			})
		}
	}

	return out
}
