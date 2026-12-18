// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"

	"dagger/dagger-validate/internal/dagger"
)

// projectReadmesFiles is what ProjectReadmes reads: what each project holds.
var projectReadmesFiles = declaration.Files{Inputs: []string{workspace.Modules + "/*/*/*"}}

// ProjectReadmes fails when a project under modules has no README.
//
// A project's README is where a reviewer starts: what the project is for here,
// and below it the commands that run it and the pins it installs. A project
// without a README would go undocumented with nothing failing. A project is any
// directory modules/<owner>/<repo> that holds something, a Dagger module or
// not, such as a library or a KRM function.
// +check
func (*DaggerValidate) ProjectReadmes(ctx context.Context, ws *dagger.Workspace) error {
	src := projectReadmesFiles.Source(ws)

	contents, err := src.Glob(ctx, workspace.ProjectDir("*/*/*"))
	if err != nil {
		return err
	}

	readmes, err := src.Glob(ctx, workspace.ProjectDir("*/*/README.md"))
	if err != nil {
		return err
	}

	if missing := missingReadmes(contents, readmes); len(missing) > 0 {
		return fmt.Errorf("these projects have no README.md; write one saying what the project is "+
			"for here:\n%s", strings.Join(missing, "\n"))
	}

	return nil
}

// moduleNamesFiles is what ModuleNames reads: the modules dagger.toml records.
var moduleNamesFiles = declaration.Files{Inputs: []string{declaration.Config}}

// ModuleNames fails when a module is not named for its directory.
//
// A module in modules/<owner>/<repo>/cmd/<dir> that builds or runs a tool
// is named <dir>, the name the tool's own binary has and dagger call takes, but
// for the Go toolchain's, cmd/golang, since the Go SDK names the dagger/go
// dependency of every module go. One in a generate, transform or validate
// directory does that job for the project, and is named <repo>-<dir>, such as
// r-validate for modules/o/r/cmd/validate. The name is then fixed by the
// path, and the path by the name.
// +check
func (*DaggerValidate) ModuleNames(ctx context.Context, ws *dagger.Workspace) error {
	modules, err := modules(ctx, moduleNamesFiles.Source(ws))
	if err != nil {
		return err
	}

	if wrong := misnamedModules(modules); len(wrong) > 0 {
		return fmt.Errorf("these modules are not named for their directories:\n%s",
			strings.Join(wrong, "\n"))
	}

	return nil
}

// modules returns the workspace's own modules, by name, with each one's
// directory, as dagger.toml records them.
func modules(ctx context.Context, src *core.Directory) (map[string]string, error) {
	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, err
	}

	return daggertoml.Modules(contents)
}

// missingReadmes returns, sorted, the directories of the projects holding one
// of paths whose README is not among readmes.
func missingReadmes(paths, readmes []string) []string {
	var missing []string

	for _, source := range paths {
		name, ok := workspace.Project(source)

		p := workspace.ProjectDir(name)
		if ok && !slices.Contains(readmes, p+"/README.md") && !slices.Contains(missing, p) {
			missing = append(missing, p)
		}
	}

	slices.Sort(missing)

	return missing
}

// moduleName returns the name of the module whose source is source, a
// directory under modules: <dir> for a tool's, <repo>-<dir> for a role's, with
// a hyphen for each dot of the repo's name, such as conventionalcommits.org,
// since a module's name becomes the name of its main type, which holds none.
func moduleName(source string) string {
	dir := path.Base(declaration.DaggerModuleHome(source))
	if !workspace.IsRole(dir) {
		return dir
	}

	p, _ := workspace.Project(source)

	return strings.ReplaceAll(path.Base(p), ".", "-") + "-" + dir
}

// misnamedModules returns, sorted, each module under modules whose name does not
// match its directory, with the name it should have. A module whose source is
// a .dagger directory, such as a KRM function's, is named for the directory
// holding it.
func misnamedModules(modules map[string]string) []string {
	var wrong []string

	for name, source := range modules {
		if _, ok := workspace.Project(source); !ok {
			continue
		}

		if want := moduleName(source); name != want {
			wrong = append(wrong, fmt.Sprintf("%s: %s, want %s", source, name, want))
		}
	}

	slices.Sort(wrong)

	return wrong
}
