// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/exp-validate/internal/dagger"
	"dagger/exp-validate/internal/dagger/clients/apidiff"
	gotool "dagger/exp-validate/internal/dagger/clients/golang"
)

const (
	// binary is apidiff, by the name PATH finds it by.
	binary = "apidiff"
	// exported is where apidiff writes a module's export data.
	exported = "/tmp/module.export"
	// importable is what go list prints for a package another module can import.
	importable = "importable"
	// packageFiles is what go list prints of each package: importable, or of a
	// command, the path of each of its Go files.
	packageFiles = `{{if eq .Name "main"}}{{$dir := .Dir}}` +
		`{{range .GoFiles}}{{$dir}}/{{.}}{{"\n"}}{{end}}` +
		`{{else}}` + importable + `{{end}}`
)

// state is what a commit gives the check: its Go modules.
type state struct {
	tree *core.Directory
	// toolchain returns the container that loads the packages of the module at dir of
	// source.
	toolchain func(source *core.Directory, dir string) *core.Container
	// dirs are the modules' directories, by module path.
	dirs map[string]string
	// reads are the patterns of what loading each module's packages reads, by
	// the module's directory.
	reads map[string][]string
}

// readAt returns the state of the commit whose files tree holds.
func (v *ExpValidate) readAt(ctx context.Context, tree *core.Directory) (*state, error) {
	mods, err := gomodule.GoModules(ctx, tree)
	if err != nil {
		return nil, err
	}

	reads, err := gomodule.PackagesIn(ctx, treedirectory.Tree{Directory: tree})
	if err != nil {
		return nil, err
	}

	s := &state{
		tree: tree, toolchain: v.toolchain, dirs: make(map[string]string, len(mods)), reads: reads,
	}
	for _, m := range mods {
		s.dirs[m.Module] = m.Path
	}

	return s, nil
}

// toolchain returns the Go toolchain's container with apidiff in it and the module at dir
// of source as its working directory, which takes the private modules from where the
// settings say.
func (v *ExpValidate) toolchain(source *core.Directory, dir string) *core.Container {
	return gotool.New(gotool.GolangOpts{Source: source}).WithWorkDir(dir).
		WithPrivate(gotool.GolangWithPrivateOpts{
			Patterns: v.Private, Modules: v.PrivateModules,
		}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
		}).
		Ctr().
		WithFile("/usr/local/bin/"+binary, apidiff.New().Binary())
}

// source returns the files loading the packages of the module at dir reads.
func (s *state) source(dir string) *core.Directory {
	return s.tree.Filter(dagger.DirectoryFilterOpts{Include: s.reads[dir]})
}

// libraries returns the module paths of the library modules, as the directive package
// finds them, sorted.
func (s *state) libraries(ctx context.Context) ([]string, error) {
	contents, err := gomodule.GoModContents(ctx, s.tree)
	if err != nil {
		return nil, err
	}

	mods := make(map[string][]byte, len(contents))
	for dir, c := range contents {
		mods[dir] = []byte(c)
	}

	repository, err := directive.Read(ctx, treedirectory.Tree{Directory: s.tree}, mods)
	if err != nil {
		return nil, err
	}

	dirs, err := repository.Libraries()
	if err != nil {
		return nil, err
	}

	var found []string

	for _, module := range slices.Sorted(maps.Keys(s.dirs)) {
		if slices.Contains(dirs, s.dirs[module]) {
			found = append(found, module)
		}
	}

	return found, nil
}

// digest returns the digest of the files loading module's packages reads, or ""
// when s has no such module.
func (s *state) digest(ctx context.Context, module string) (string, error) {
	dir, ok := s.dirs[module]
	if !ok {
		return "", nil
	}

	return s.source(dir).Digest(ctx)
}

// export returns the export data of module's packages, as apidiff writes it, or
// nil when s has no such module, or one with no package another can import.
// Commands are left out, by removing their files, since apidiff takes each
// package of a module.
func (s *state) export(ctx context.Context, module string) (*core.File, error) {
	dir, ok := s.dirs[module]
	if !ok {
		return nil, nil //nolint:nilnil // a module that is gone is an answer, not a failure
	}

	ctr := s.toolchain(s.source(dir), dir).WithEnvVariable("GOWORK", "off")

	listed, err := ctr.WithExec([]string{"go", "list", "-f", packageFiles, "./..."}).Stdout(ctx)
	if err != nil {
		return nil, err
	}

	all := strings.Fields(listed)

	commands := slices.DeleteFunc(slices.Clone(all), func(f string) bool { return f == importable })
	if len(commands) == len(all) {
		return nil, nil //nolint:nilnil // as above: nothing of it can be imported
	}

	if len(commands) > 0 {
		ctr = ctr.WithoutFiles(commands)
	}

	return ctr.WithExec([]string{binary, "-m", "-w", exported, module}).File(exported), nil
}

// dirsOf returns the directories of modules, module paths of s.
func (s *state) dirsOf(modules []string) []string {
	dirs := make([]string, 0, len(modules))
	for _, m := range modules {
		dirs = append(dirs, s.dirs[m])
	}

	return dirs
}
