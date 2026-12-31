// Package main is a Dagger module that checks the workspace's packages against
// its import rules with importvet.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	pathpkg "path"
	"path/filepath"
	"slices"
	"sync"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/importvet-validate/internal/dagger"
	gotool "dagger/importvet-validate/internal/dagger/clients/golang"
	"dagger/importvet-validate/internal/dagger/clients/importvet"
)

const (
	// config is the name of an importvet rule file.
	config = ".importvet.yaml"
	// installed is where importvet is put in the Go toolchain's container.
	installed = "/usr/local/bin/importvet"
)

// ImportvetValidate checks the workspace's import rules with importvet.
type ImportvetValidate struct {
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// New returns the checks.
func New(
	// The Go modules to ask no public host about, a value of GOPRIVATE, such as
	// example.com/team: the one the update policy states, when it does.
	// +optional
	private string,
	// Those modules, laid out as a Go module proxy serves them, so that the check
	// needs no access to their hosts. One that is not there is fetched from its own.
	// +optional
	privateModules *dagger.Directory,
	// Where to read the other modules, a value of GOPROXY, such as
	// https://go.example.com/mirror: the one the update policy states, when it does.
	// +optional
	moduleProxy string,
	// The checksum database to check them by, a value of GOSUMDB: the one the update
	// policy states, when it does.
	// +optional
	checksumDatabase string,
) *ImportvetValidate {
	return &ImportvetValidate{
		Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// importsFiles is what Imports reads: the rule files, and the Go packages they
// govern.
var importsFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles, []string{"**/.importvet.yaml"}),
}

// Imports fails when a package imports a path an .importvet.yaml rule denies.
//
// The import may be direct, or through any of the package's dependencies.
// importvet reads the rule files at and below the directory it runs in, so it
// runs in each Go module that holds one. A rule file outside every Go module
// governs nothing, and fails the check. It fails too when importvet could not
// run, or found no rule file to examine, and when a rule file holds a key
// importvet does not know, which importvet itself says nothing of. Its receipt
// examines each rule file and each module importvet runs in, and finds each
// denied import, at its file, line and column, and each rule file that governs
// nothing.
// +check
func (v *ImportvetValidate) Imports(ctx context.Context, ws *dagger.Workspace) error {
	pinned, err := importvet.New().Pinned(ctx)
	run := outcome.NewRun("importvet", pinned)

	var src *core.Directory
	if err == nil {
		src, err = directory.Resolved(ctx, ws, importsFiles)
	}

	if err == nil {
		err = v.examine(ctx, src, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// examine runs importvet in each module of src that holds a rule file, and records on
// run what it examined and found.
func (v *ImportvetValidate) examine(
	ctx context.Context, src *core.Directory, run *sarif.Run,
) error {
	mods, err := gomodule.GoModules(ctx, src)
	if err != nil {
		return err
	}

	configs, err := src.Glob(ctx, "**/"+config)
	if err != nil {
		return fmt.Errorf("find %s files: %w", config, err)
	}

	err = allKnown(ctx, src, configs)
	if err != nil {
		return err
	}

	ruled, ungoverned := governed(configs, mods)

	var (
		mu     sync.Mutex
		denied []denial
	)

	err = gomodule.Each(ctx, ruled, func(ctx context.Context, t gomodule.GoModule) error {
		out, runErr := v.toolchain(src, t.Path).
			WithExec([]string{installed, "-json", "./..."}).
			Stdout(ctx)
		if runErr != nil {
			return runErr
		}

		found, parseErr := parseDenials(t, out)
		if parseErr != nil {
			return parseErr
		}

		mu.Lock()
		defer mu.Unlock()

		denied = append(denied, found...)

		return nil
	})
	if err != nil {
		return err
	}

	// Which module governs a rule file is this module's own finding. importvet
	// reads the others and the modules, and does not say which.
	outcome.Reported(run, outcome.KindFile, ungoverned...)
	outcome.Given(run, outcome.KindFile, slices.DeleteFunc(configs, func(c string) bool {
		return slices.Contains(ungoverned, c)
	})...)

	for _, m := range ruled {
		outcome.Given(run, outcome.KindDirectory, m.Path)
	}

	judge(run, denied, ungoverned)

	return nil
}

// toolchain returns the Go toolchain's container with importvet in it and the module at
// dir of src as its working directory, which takes the private modules from where the
// settings say.
func (v *ImportvetValidate) toolchain(src *core.Directory, dir string) *core.Container {
	return gotool.New(gotool.GolangOpts{Source: src}).WithWorkDir(dir).
		WithPrivate(gotool.GolangWithPrivateOpts{
			Patterns: v.Private, Modules: v.PrivateModules,
		}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
		}).
		Ctr().
		WithFile(installed, importvet.New().Binary())
}

// governed returns the modules holding a rule file, each once, and the rule
// files that lie in no module.
func governed(
	configs []string, mods []gomodule.GoModule,
) (ruled []gomodule.GoModule, ungoverned []string) {
	for _, c := range configs {
		dir := pathpkg.Dir(c)

		var owner *gomodule.GoModule

		for i := range mods {
			m := &mods[i]
			// The innermost module is the one whose packages the file governs.
			rel, err := filepath.Rel(m.Path, dir)
			if err == nil && filepath.IsLocal(rel) && (owner == nil || len(m.Path) > len(owner.Path)) {
				owner = m
			}
		}

		if owner == nil {
			ungoverned = append(ungoverned, c)

			continue
		}

		if !slices.ContainsFunc(ruled, func(m gomodule.GoModule) bool { return m.Path == owner.Path }) {
			ruled = append(ruled, *owner)
		}
	}

	return ruled, ungoverned
}
