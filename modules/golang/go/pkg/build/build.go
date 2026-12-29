// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package build builds a Go command from another project's source.
//
// It is a Go package, not a function of the golang module, so the modules that
// call it hold the one build between them and no other module's bindings
// change with it.
package build

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build/steps"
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
	// Tag is the release's tag, which must name Commit, or empty. With one, the binary
	// records the release and Commit as Go does for a build in a checkout of the tag,
	// and a command that prints the version Go recorded prints it.
	Tag string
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
	// Variables is the value to give a string variable of the command, by its
	// import path and name, as the project's own build sets its version.
	Variables map[string]string
	// Symbols keeps the binary's symbol table and debug information, which the
	// build otherwise drops. The code is the same without them, but govulncheck
	// then cannot tell which functions the binary holds, and reports
	// vulnerabilities it does not reach.
	Symbols bool

	// goos and goarch are the platform For names, or empty for the toolchain's.
	goos, goarch string
}

// For returns c, built for platform, an operating system and an architecture as
// darwin/arm64, in place of its toolchain's own. Go says which it builds for. It
// fails on a platform of another form, such as one with a variant.
func (c *Command) For(platform core.Platform) (*Command, error) {
	goos, goarch, ok := strings.Cut(string(platform), "/")
	if !ok || goos == "" || goarch == "" || strings.Contains(goarch, "/") {
		return nil, fmt.Errorf(
			"%q is not a platform to build for: want its operating system and architecture, "+
				"as darwin/arm64", platform)
	}

	to := *c
	to.goos, to.goarch = goos, goarch

	return &to, nil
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

	build := steps.Build{
		Package: c.Package, Floors: c.Floors, Variables: c.Variables, Symbols: c.Symbols,
	}

	ctr := toolchain(source)
	if c.Tag != "" {
		// The toolchain leaves out .git and every vendor directory. Go reads the release
		// from the first, and counts a file missing from the second as a change. A checkout
		// of a commit has no tag.
		ctr = ctr.WithDirectory(".", source).
			WithExec([]string{"git", "tag", "--force", c.Tag})
	}

	ctr = ctr.WithWorkdir(c.Module)
	if c.goos != "" {
		ctr = ctr.WithEnvVariable("GOOS", c.goos).WithEnvVariable("GOARCH", c.goarch)
	}

	for _, command := range build.Commands(output) {
		ctr = ctr.WithExec(command)
	}

	return ctr.File(output)
}
