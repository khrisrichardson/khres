// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"dagger/golang/internal/dagger"
)

const (
	// moduleCache is GOMODCACHE, where the go command unpacks modules.
	moduleCache = "/go/pkg/mod"
	// downloads is the part of a module cache that holds modules as they were
	// downloaded: their zips, go.mod files and checksums.
	downloads = "/cache/download"
	// unpacked is the module cache of the step that fetches, which starts empty,
	// so what it holds is what that step fetched.
	unpacked = "/unpacked"
	// fetched is where that step leaves its downloads.
	fetched = "/fetched"
)

// fetch downloads the build list of the Go module in the working directory,
// first into the shared module cache, over the network, and then from there into
// an empty one, which alone tells what this module needs. It is one step, since
// the shared cache may be gone by the time a second one runs. The empty one asks that
// cache for the private modules too, which GOPRIVATE would have it ask their hosts for.
const fetch = "go mod download && " +
	goPrivate + "= GOMODCACHE=" + unpacked + " " +
	"GOPROXY=file://" + moduleCache + downloads + " GOSUMDB=off " +
	"go mod download && " +
	// A Go module that requires no other downloads nothing.
	"mkdir -p " + unpacked + downloads + " && cp -R " + unpacked + downloads + " " + fetched

// moduleFiles are the files the go command reads a build list from.
var moduleFiles = []string{"**/go.mod", "**/go.sum", "go.work", "go.work.sum"}

// Modules returns the modules that the Go module in the working directory
// needs, as go mod download fetches them, for WithModules. The step that fetches
// them has the network, and holds the source's go.mod, go.sum and go.work files
// and no other. It takes the private modules from where WithPrivate says,
// and the others from where WithModuleProxy does.
func (m *Golang) Modules(ctx context.Context) (*dagger.Directory, error) {
	source := m.Source
	if source == nil {
		source = core.NewDirectory()
	}

	files := core.NewDirectory().WithDirectory(".", source,
		dagger.DirectoryWithDirectoryOpts{Include: moduleFiles})

	g, err := New(files).WithPrivate(ctx, m.Private, m.PrivateModules)
	if err != nil {
		return nil, err
	}

	if g, err = g.WithModuleProxy(m.ModuleProxy, m.ChecksumDatabase); err != nil {
		return nil, err
	}

	return g.Ctr.
		WithWorkdir(workDir(m.WorkDir)).
		WithMountedTemp(unpacked, dagger.ContainerWithMountedTempOpts{Disk: true}).
		WithExec([]string{"sh", "-c", fetch}).
		Directory(fetched), nil
}

// WithModules has every command that follows take the modules it needs from
// modules, which Modules returned, and never download one: a command that needs
// another fails, and names it. GOPROXY is where they are, as a file URL. Only go
// mod still reaches the module proxy.
func (m *Golang) WithModules(modules *dagger.Directory) *Golang {
	return m.WithCtr(m.Ctr.
		// Unpacked anew by each command, on disk, as they can be too large for
		// memory: a shared cache would hide a module this one's fetch left out.
		WithMountedTemp(moduleCache, dagger.ContainerWithMountedTempOpts{Disk: true}).
		WithMountedDirectory(moduleCache+downloads, modules).
		WithEnvVariable(goProxy, "file://"+moduleCache+downloads).
		// The private ones are there too, and GOPRIVATE would have Go ask their hosts.
		WithEnvVariable(goPrivate, "").
		// The step that fetched them checked them.
		WithEnvVariable(goSumDB, "off"))
}
