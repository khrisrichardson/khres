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

	"dagger.io/dagger/core"
	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// pinning returns the notes' section on how to pin a module of repository at p, made from
// head, whose previous release before names, or nil when there is none.
func pinning(
	ctx context.Context, repository string, p *Plan, head, before *core.GitRef,
) (string, error) {
	now, err := modulesAt(ctx, treedirectory.Tree{Directory: head.Tree()}, repository)
	if err != nil {
		return "", fmt.Errorf("read the modules: %w", err)
	}

	var had release.Modules

	if before != nil {
		had, err = modulesAt(ctx, treedirectory.Tree{Directory: before.Tree()}, repository)
		if err != nil {
			return "", fmt.Errorf("read the modules of %s: %w", p.Previous, err)
		}
	}

	return release.Pinning(repository, p.Version, p.Commit, p.Previous, now, had), nil
}

// modulesAt returns the modules of source that another repository can pin: each Dagger module,
// and each Go module whose path is its directory in repository, since go get finds no other.
//
// It leaves out those that Go keeps to their repository, in or below an internal or a testdata
// directory, and those below a directory of the root whose name starts with a dot.
func modulesAt(
	ctx context.Context, source tree.Tree, repository string,
) (release.Modules, error) {
	found := release.Modules{Dagger: map[string]string{}}

	manifests, err := source.Glob(ctx, "**/"+manifest.File)
	if err != nil {
		return found, err
	}

	for _, file := range manifests {
		if kept(file) {
			continue
		}

		if found.Dagger[path.Dir(file)], err = manifestName(ctx, source, file); err != nil {
			return found, err
		}
	}

	mods, err := source.Glob(ctx, "**/go.mod")
	if err != nil {
		return found, err
	}

	for _, file := range mods {
		if kept(file) {
			continue
		}

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return found, err
		}

		if dir := path.Dir(file); modfile.ModulePath([]byte(contents)) == path.Join(repository, dir) {
			found.Libraries = append(found.Libraries, dir)
		}
	}

	return found, nil
}

// manifestName returns the name that file, a Dagger module's manifest in source, gives it.
func manifestName(ctx context.Context, source tree.Tree, file string) (string, error) {
	contents, err := source.Contents(ctx, file)
	if err != nil {
		return "", err
	}

	return manifest.Name(file, contents)
}

// kept reports whether what is in file is for its own repository alone.
func kept(file string) bool {
	dirs := strings.Split(path.Dir(file), "/")

	return dirs[0] != "." && strings.HasPrefix(dirs[0], ".") ||
		slices.Contains(dirs, "internal") || slices.Contains(dirs, "testdata")
}

// checkRepository returns why repository is not the address of one, or nil.
func checkRepository(repository string) error {
	host, name, _ := strings.Cut(repository, "/")
	if !strings.Contains(host, ".") || name == "" || path.Clean(repository) != repository {
		return fmt.Errorf("%w: %q", errRepository, repository)
	}

	return nil
}

// errRepository is the error of a repository that is no address.
var errRepository = errors.New("the repository is not written as github.com/owner/name")
