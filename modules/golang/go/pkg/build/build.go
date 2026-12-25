// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package build builds a Go command from another project's source.
//
// It is a Go package, not a function of the golang module, so the modules that
// call it hold the one build between them and no other module's bindings
// change with it.
package build

import (
	"maps"
	"slices"

	"dagger.io/dagger/core"
)

// output is where the build writes the binary, outside the source.
const output = "/out/binary"

// Command is a Go command to build, and the source it is built from.
type Command struct {
	// Repo is the URL of the Git repository that holds the source.
	Repo string
	// Commit is the commit to build. It is not a tag or a branch, which can
	// move.
	Commit string
	// Module is the directory of the go.mod the command is built in, relative to
	// the root of the repository.
	Module string
	// Package is the main package, relative to Module.
	Package string
	// Files are written into the source before the build, by their path from the
	// root of the repository: what the project's own build writes for its code
	// to embed.
	Files map[string]string
	// Floors is the version to raise a Go module the build uses to, by module
	// path, such as the release that fixes a known vulnerability the pinned
	// go.mod still requires, or the first that builds with this Go. go get
	// sets each version as given, so one below what the build uses lowers it.
	Floors map[string]string
	// Symbols keeps the binary's symbol table and debug information, which the
	// build otherwise drops. The code is the same without them, but govulncheck
	// then cannot tell which functions the binary holds, and reports
	// vulnerabilities it does not reach.
	Symbols bool
}

// Binary returns c's executable. toolchain returns a Go toolchain container
// with source, the whole repository, as its working directory.
func (c *Command) Binary(
	toolchain func(source *core.Directory) *core.Container,
) *core.File {
	source := core.Git(c.Repo).Commit(c.Commit).Tree()
	for _, path := range slices.Sorted(maps.Keys(c.Files)) {
		source = source.WithNewFile(path, c.Files[path])
	}

	ctr := toolchain(source).WithWorkdir(c.Module)
	for _, command := range c.commands() {
		ctr = ctr.WithExec(command)
	}

	return ctr.File(output)
}

// commands returns what builds c in its module's directory: one go get of
// every floor, so that go settles them together, when it has any, then go build.
// That go get names the package too. Of the floors alone, it would leave out of
// go.sum the sum of the go.mod of a module that a raised one newly needs, which
// go build then fails on.
//
// The build trims the paths of the source, the module cache and the toolchain,
// so the binary does not depend on where it was built.
func (c *Command) commands() [][]string {
	build := []string{"go", "build", "-trimpath", "-o", output}
	if !c.Symbols {
		build = append(build, "-ldflags=-s")
	}

	build = append(build, c.Package)
	if len(c.Floors) == 0 {
		return [][]string{build}
	}

	get := []string{"go", "get"}
	for _, module := range slices.Sorted(maps.Keys(c.Floors)) {
		get = append(get, module+"@"+c.Floors[module])
	}

	return [][]string{append(get, c.Package), build}
}
