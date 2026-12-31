// Package main is a Dagger module that checks the licenses of the workspace's Go
// dependencies with go-licenses.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/go-licenses-validate/internal/dagger"
	golicenses "dagger/go-licenses-validate/internal/dagger/clients/go-licenses"
	gotool "dagger/go-licenses-validate/internal/dagger/clients/golang"
)

// GoLicensesValidate checks the licenses of the workspace's Go dependencies.
type GoLicensesValidate struct {
	// Allowed are the licenses a dependency may have.
	Allowed []string
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// New returns the checks, allowing the licenses allowed.
func New(
	// The licenses a dependency may have, as go-licenses names them, by SPDX
	// identifier, such as Apache-2.0. The check can't run without one, since which
	// licenses a repository can use is its own to say.
	// +optional
	allowed []string,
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
) *GoLicensesValidate {
	return &GoLicensesValidate{
		Allowed: allowed, Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// installed is where go-licenses is put in the Go toolchain's container.
const installed = "/usr/local/bin/go-licenses"

// modulesFiles is what the check of each Go module reads: the module's Go packages
// and those they import of the modules it replaces, which module.Packages finds.
var modulesFiles = declaration.Files{Collection: module.Packages}

// Modules returns the workspace's Go modules, each checked by a check of its own
// that holds the packages it builds from.
func (v *GoLicensesValidate) Modules(
	ctx context.Context, ws *dagger.Workspace,
) (*GoModules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesFiles)
	if err != nil {
		return nil, err
	}

	return &GoModules{
		Paths: paths, Root: root, Allowed: v.Allowed,
		Private: v.Private, PrivateModules: v.PrivateModules,
		ModuleProxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
	}, nil
}

// GoModules are the workspace's Go modules, keyed by directory.
// +collection
type GoModules struct {
	// Paths are the modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any module's check may read.
	Root *dagger.Directory
	// Allowed are the licenses a dependency may have.
	Allowed []string
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// Module returns the Go module at path.
// +get
func (m *GoModules) Module(ctx context.Context, path string) (*GoModule, error) {
	source, err := collection.Source(ctx, m.Root, modulesFiles, path)
	if err != nil {
		return nil, err
	}

	return &GoModule{
		Path: path, Source: source, Allowed: m.Allowed,
		Private: m.Private, PrivateModules: m.PrivateModules,
		ModuleProxy: m.ModuleProxy, ChecksumDatabase: m.ChecksumDatabase,
	}, nil
}

// GoModule is one Go module, with the packages it builds from. It is not named
// Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds the module's Go packages and those they import of the modules it
	// replaces.
	Source *dagger.Directory
	// Allowed are the licenses a dependency may have.
	Allowed []string
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// Licenses fails when a dependency's license is missing, unknown or not allowed.
//
// It fails too when go-licenses could not tell.
//
// go-licenses finds the license file of each package the module builds or tests
// with, directly or not, and names its license from its full text. Where the file only
// gives notice of a license, the check names it with go-licenses' own classifier. The
// modules of the workspace itself are left out: their license is the repository's own.
// Its receipt examines the module's go.mod and each library go-licenses names, and finds
// each whose license is refused, in that go.mod. A dependency go-licenses does not name
// is one it did not read, so the check could not run.
// +check
func (m *GoModule) Licenses(ctx context.Context) error {
	run := m.licensesRun(ctx)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// licensesRun returns the receipt of a run of go-licenses on the module, however it
// ended.
func (m *GoModule) licensesRun(ctx context.Context) *sarif.Run {
	checker := golicenses.New()

	// go-licenses runs the go command, which its own image lacks, so it runs in the Go
	// toolchain's container, which is given the modules, so it downloads none.
	g := gotool.New(gotool.GolangOpts{Source: m.Source}).WithWorkDir(m.Path).
		WithPrivate(gotool.GolangWithPrivateOpts{Patterns: m.Private, Modules: m.PrivateModules}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: m.ModuleProxy, ChecksumDatabase: m.ChecksumDatabase,
		})
	checker = checker.WithCtr(g.WithModules(g.Modules()).Ctr().
		WithFile(installed, checker.Binary()).WithEntrypoint([]string{installed}))

	version, err := checker.Pinned(ctx)
	run := outcome.NewRun("go-licenses", version)

	if err == nil {
		err = m.check(ctx, checker, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}

// errNoneAllowed is why a check given no license to allow could not run.
var errNoneAllowed = errors.New(
	"no license is allowed: name each a dependency may have in the allowed setting")

// check runs go-licenses on the module and fills run with the libraries it named and
// those refused, and returns why it could not run, if it could not.
func (m *GoModule) check(
	ctx context.Context, checker *golicenses.GoLicenses, run *sarif.Run,
) error {
	if len(m.Allowed) == 0 {
		return errNoneAllowed
	}

	listed, err := checker.Ctr().
		WithExec([]string{"go", "list", "-deps", "-test", "-json", "./..."}).Stdout(ctx)
	if err != nil {
		return fmt.Errorf("list the module's packages: %w", err)
	}

	own, dependencies, err := modulesOf(listed)
	if err != nil {
		return err
	}

	// go-licenses takes a package below its Go root for one of the standard library,
	// and has no root of its own when its build records none: then it takes every
	// package for one, and names nothing.
	root, err := checker.Ctr().WithExec([]string{"go", "env", "GOROOT"}).Stdout(ctx)
	if err != nil {
		return fmt.Errorf("find the Go root: %w", err)
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts.
	_, err = checker.Ctr().WithEnvVariable("GOROOT", strings.TrimSpace(root)).
		WithExec(args(own), core.ContainerWithExecOpts{UseEntrypoint: true}).Sync(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, stderr = exited.ExitCode, exited.Stderr
	} else if err != nil {
		return err
	}

	run.Invocations[0].WithExitCode(code)

	found, err := named(code, stderr, dependencies)
	if err != nil {
		return err
	}

	if found, err = noticed(ctx, checker, found, dependencies); err != nil {
		return err
	}

	m.judge(run, found)

	return nil
}

// modulesOf returns the paths of the modules that hold the packages listed names, the
// output of go list -deps -json: those of the workspace, own, and the others.
func modulesOf(listed string) (own, dependencies []string, err error) {
	packages, err := golist.OwnPackages(listed)
	if err != nil {
		return nil, nil, err
	}

	for _, p := range packages {
		own = append(own, p.Module)
	}

	slices.Sort(own)
	own = slices.Compact(own)

	for decoder := json.NewDecoder(strings.NewReader(listed)); ; {
		var pkg struct {
			Module *struct {
				Path string `json:"Path"`
			} `json:"Module"`
		}

		err = decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, nil, fmt.Errorf("read go list's packages: %w", err)
		}

		if pkg.Module != nil && !slices.Contains(own, pkg.Module.Path) {
			dependencies = append(dependencies, pkg.Module.Path)
		}
	}

	slices.Sort(dependencies)

	return own, slices.Compact(dependencies), nil
}

// none is a license no dependency has.
const none = "none"

// args returns go-licenses' arguments: it checks every dependency of the packages
// below the working directory, those of their tests too, but for the packages of the
// modules own. It is told to allow no license, so that it names each library with its
// license. One it is told to allow it passes without a word, as it does one it did not
// read.
func args(own []string) []string {
	ignored := make([]string, len(own))
	for i, path := range own {
		ignored[i] = "--ignore=" + path
	}

	return append(
		[]string{"check", "./...", "--include_tests", "--allowed_licenses=" + none}, ignored...)
}
