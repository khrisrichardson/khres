// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/module"

	"dagger.io/dagger/core"

	"dagger/golang/internal/dagger"
)

const (
	// goPrivate names the modules the go command asks no public host about.
	goPrivate = "GOPRIVATE"
	// versionsDir is the directory of a module's versions, below the module's own, in a
	// Go module proxy and in a module cache's downloads alike.
	versionsDir = "@v"
)

// errNotPrivate is why a module among the private ones is refused.
var errNotPrivate = errors.New("the private patterns do not name it")

// WithPrivate has every command that follows ask no public host about the modules that
// patterns names, a value of GOPRIVATE: neither a module proxy nor a checksum database.
// It takes them from modules, a directory laid out as a Go module proxy, and one that is
// not there from its own host. go.sum still says what each must hold. Without patterns or
// modules it changes nothing.
//
// It fails when modules holds one that patterns does not name, since the public hosts
// would be asked about that one.
func (m *Golang) WithPrivate(
	ctx context.Context,
	// The private modules, as GOPRIVATE names them: a comma-separated list of
	// patterns, each a prefix of a module's path, such as example.com/team.
	// +optional
	patterns string,
	// The private modules themselves, as a Go module proxy serves them: a version of
	// example.com/team/app is example.com/team/app/@v/v1.0.0.info, .mod and .zip.
	// +optional
	modules *dagger.Directory,
) (*Golang, error) {
	out := *m
	out.Private, out.PrivateModules = patterns, modules

	if patterns != "" {
		out.Ctr = out.Ctr.WithEnvVariable(goPrivate, patterns)
	}

	if modules == nil {
		return &out, nil
	}

	found, err := modules.Glob(ctx, "**/"+versionsDir)
	if err != nil {
		return nil, fmt.Errorf("find the private modules: %w", err)
	}

	dirs, err := privateDirs(found, patterns)
	if err != nil {
		return nil, err
	}

	for _, dir := range dirs {
		// Mounted, not copied: the module cache is a volume that may be emptied between
		// two steps, and may hold what an earlier run took a version to be. A checksum
		// beside a zip is left out, since Go would trust it and not read the zip.
		out.Ctr = out.Ctr.WithMountedDirectory(moduleCache+downloads+"/"+dir,
			modules.Directory(dir).Filter(core.DirectoryFilterOpts{
				Include: []string{"*.info", "*.mod", "*.zip"},
			}))
	}

	return &out, nil
}

// privateDirs returns the directories of versions among found, sorted, each of a module
// that patterns names.
func privateDirs(found []string, patterns string) ([]string, error) {
	dirs := make([]string, 0, len(found))

	for _, dir := range found {
		dir = strings.Trim(dir, "/")

		name, err := module.UnescapePath(path.Dir(dir))
		if err != nil {
			return nil, fmt.Errorf("read the private modules: %w", err)
		}

		if !module.MatchPrefixPatterns(patterns, name) {
			return nil, fmt.Errorf("private module %s: %w", name, errNotPrivate)
		}

		dirs = append(dirs, dir)
	}

	slices.Sort(dirs)

	return dirs, nil
}
