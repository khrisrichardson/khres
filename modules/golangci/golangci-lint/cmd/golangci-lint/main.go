// Package main is a Dagger module for golangci-lint, built from source at the
// commit of the tag pinned in env.yaml, with the workspace's linters and Go
// toolchain, with a cache volume and one method per subcommand. It builds
// golangci-lint at that commit, has it rebuild itself from the same commit with
// this repository's own linters, and runs it in this repository's Go toolchain,
// with a cache volume for its analysis cache, one per commit, set of linters
// and configuration, so nothing but dagger is needed on the host.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build"

	"dagger/golangci-lint/internal/dagger"
	gotool "dagger/golangci-lint/internal/dagger/clients/golang"

	"dagger.io/dagger/core"
	"go.yaml.in/yaml/v3"
)

const (
	// repo is the Git repository golangci-lint is built from, by the URL that
	// golangci-lint custom clones, which is also the setter of its pin in
	// env.yaml.
	repo = "https://github.com/golangci/golangci-lint.git"
	// clone is where the pinned commit of repo is for golangci-lint custom to
	// clone.
	clone = "/source"
	// mount is where the source directory is mounted.
	mount = "/mnt"
	// binName is the name of golangci-lint's executable and command, and the
	// prefix of its caches.
	binName = "golangci-lint"
)

// GolangciLint runs golangci-lint against a source directory.
type GolangciLint struct {
	// The container with golangci-lint as its entrypoint.
	Ctr *dagger.Container
}

// New builds golangci-lint with this repository's linters and, when source is
// given, mounts it with the working directory set to path inside it.
func New(
	ctx context.Context,
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to lint from, such as one Go module of a
	// repository whose modules depend on each other by relative path.
	// +optional
	// +default="."
	path string,
) (*GolangciLint, error) {
	tag, commit, err := pinnedCommit(repo)
	if err != nil {
		return nil, err
	}

	command := build.Command{
		// Not the tag, which can be moved: the git pin transformer fails on a
		// tag that names another commit than the one pinned.
		Repo: repo, Commit: commit, Module: ".", Package: "./cmd/" + binName,
	}
	stock := command.Binary(func(tree *core.Directory) *core.Container {
		return gotool.New(gotool.GolangOpts{Source: tree}).Ctr()
	})

	// Rebuilt by golangci-lint custom, from the same commit, with this
	// repository's own linters, module plugins in linters/, as Talos builds its
	// loglinter. The rebuild uses the project's own Go toolchain: a linter can
	// only load packages whose go directive is no newer than the Go it was
	// built with.
	linters := core.NewCurrentModule().Source().Directory("linters")

	files, err := linters.Glob(ctx, "**/*.go")
	if err != nil {
		return nil, fmt.Errorf("linters: %w", err)
	}

	config, err := customConfig(tag, files)
	if err != nil {
		return nil, err
	}

	// golangci-lint custom clones repo from GitHub at the tag, whatever commit
	// that names by then. Git's insteadOf has it clone the pinned commit from
	// the container instead, by the same tag, and git may use no other
	// protocol, so a clone from another URL fails.
	bin := gotool.New().Ctr().
		WithFile("/usr/local/bin/"+binName, stock).
		WithDirectory(clone, core.Git(repo).Commit(commit).Tree()).
		WithExec([]string{"git", "-C", clone, "tag", "--force", tag, commit}).
		WithEnvVariable("GIT_ALLOW_PROTOCOL", "file").
		WithEnvVariable("GIT_CONFIG_COUNT", "1").
		WithEnvVariable("GIT_CONFIG_KEY_0", "url.file://"+clone+".insteadOf").
		WithEnvVariable("GIT_CONFIG_VALUE_0", repo).
		WithDirectory("/build/linters", linters).
		WithNewFile("/build/.custom-gcl.yml", config).
		WithWorkdir("/build").
		WithExec([]string{binName, "custom"}).
		File("/build/out/golangci-lint")
	// The analysis cache is one per commit, set of linters and configuration:
	// a cache that a build with other linters filled replayed their findings.
	// It is named for what the build is made from, not for the binary, since
	// golangci-lint custom stamps the time it ran into the binary: each rebuild
	// would start an empty cache, and on a fresh engine, such as CI's, every
	// run rebuilds.
	key, err := buildKey(ctx, commit, linters, config)
	if err != nil {
		return nil, err
	}

	cache := core.NewCacheVolume(binName + "-" + key)

	ctr := gotool.New().Ctr().
		WithFile("/usr/local/bin/"+binName, bin).
		WithMountedCache("/root/.cache/"+binName, cache).
		WithEntrypoint([]string{binName})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &GolangciLint{Ctr: ctr}, nil
}

// buildKey returns a hex digest of what golangci-lint custom builds from:
// golangci-lint's commit, the linters and the build's configuration.
func buildKey(
	ctx context.Context, commit string, linters *core.Directory, config string,
) (string, error) {
	lintersDigest, err := linters.Digest(ctx)
	if err != nil {
		return "", fmt.Errorf("linters: %w", err)
	}

	h := sha256.New()
	for _, part := range []string{commit, lintersDigest, config} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// Pinned returns the tag of golangci-lint pinned in env.yaml, for a module that
// must build against the same one.
func (*GolangciLint) Pinned() (string, error) {
	tag, _, err := pinnedCommit(repo)

	return tag, err
}

// WithCtr returns a GolangciLint running in ctr.
func (*GolangciLint) WithCtr(ctr *dagger.Container) *GolangciLint {
	return &GolangciLint{Ctr: ctr}
}

// WithExec runs golangci-lint with args and returns the GolangciLint left after it.
func (m *GolangciLint) WithExec(args []string) *GolangciLint {
	return &GolangciLint{Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true})}
}

// Terminal opens an interactive shell in the container.
func (m *GolangciLint) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}

// linters is the module of this repository's golangci-lint module plugins,
// one per package directory of linters/, beside the internal packages they
// share.
const linters = "github.com/khrisrichardson/khres/modules/golangci/golangci-lint/" +
	"cmd/golangci-lint/linters"

// custom is the .custom-gcl.yml that golangci-lint custom builds from.
type custom struct {
	Version     string   `yaml:"version"`
	Name        string   `yaml:"name"`
	Destination string   `yaml:"destination"`
	Plugins     []plugin `yaml:"plugins"`
}

// plugin is a module plugin of a .custom-gcl.yml: a package of a module in a
// local directory.
type plugin struct {
	Module string `yaml:"module"`
	Import string `yaml:"import"`
	Path   string `yaml:"path"`
}

// customConfig returns the .custom-gcl.yml that builds golangci-lint version
// with the module plugins of linters/, whose Go files, relative to it, are
// given: each directory holding a Go file that is not a test is a plugin's
// package, except internal/ and testdata/ and what they hold, and the module's
// own root.
func customConfig(version string, files []string) (string, error) {
	c := custom{Version: version, Name: binName, Destination: "./out"}

	var dirs []string

	for _, file := range files {
		dir := pathpkg.Dir(file)
		if dir == "." || strings.HasSuffix(file, "_test.go") {
			continue
		}

		elements := strings.Split(dir, "/")
		if elements[0] == "internal" || slices.Contains(elements, "testdata") {
			continue
		}

		dirs = append(dirs, dir)
	}

	slices.Sort(dirs)

	for _, dir := range slices.Compact(dirs) {
		c.Plugins = append(c.Plugins, plugin{
			Module: linters, Import: linters + "/" + dir, Path: "./linters",
		})
	}

	var b strings.Builder

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)

	if err := enc.Encode(c); err != nil {
		return "", fmt.Errorf("write .custom-gcl.yml: %w", err)
	}

	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("write .custom-gcl.yml: %w", err)
	}

	return b.String(), nil
}
