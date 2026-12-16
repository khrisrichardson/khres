// Package main is a Dagger module for golangci-lint, from the Wolfi package
// pinned in env.yaml, rebuilt with the workspace's linters and Go toolchain,
// with a cache volume and one method per subcommand. It takes golangci-lint
// from Wolfi's package, at the version pinned in env.yaml, rebuilds it with
// this repository's own linters and Go toolchain, and runs it there, with a
// cache volume for its analysis cache, one per release, set of linters and
// configuration, so nothing but dagger is needed on the host.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/golangci-lint/internal/dagger"
	gotool "dagger/golangci-lint/internal/dagger/clients/golang"
	"dagger/golangci-lint/internal/dagger/clients/wolfi"

	"dagger.io/dagger/core"
	"go.yaml.in/yaml/v3"
)

// envFile pins the Wolfi package that provides golangci-lint, which its setter names.
//
//go:embed env.yaml
var envFile []byte

const (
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
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}
	// The one package is golangci-lint's, whose version names the release that
	// golangci-lint custom rebuilds; a second would leave unclear which it is.
	if len(packages) != 1 {
		return nil, fmt.Errorf("env.yaml pins %q: want golangci-lint's Wolfi package alone", packages)
	}

	_, version, _ := strings.Cut(packages[0], "=")

	tag, err := wolfios.ReleaseTag(version)
	if err != nil {
		return nil, fmt.Errorf("env.yaml: %s: %w", packages[0], err)
	}

	stock := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		File("/usr/bin/golangci-lint")

	// Rebuilt by golangci-lint custom, from the same release, with this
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

	bin := gotool.New().Ctr().
		WithFile("/usr/local/bin/"+binName, stock).
		WithDirectory("/build/linters", linters).
		WithNewFile("/build/.custom-gcl.yml", config).
		WithWorkdir("/build").
		WithExec([]string{binName, "custom"}).
		File("/build/out/golangci-lint")
	// The analysis cache is one per release, set of linters and configuration:
	// a cache that a build with other linters filled replayed their findings.
	// It is named for what the build is made from, not for the binary, since
	// golangci-lint custom stamps the time it ran into the binary: each rebuild
	// would start an empty cache, and on a fresh engine, such as CI's, every
	// run rebuilds.
	key, err := buildKey(ctx, stock, linters, config)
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

// buildKey returns a hex digest of what golangci-lint custom builds from: the
// stock binary, the linters and the build's configuration.
func buildKey(
	ctx context.Context, stock *core.File, linters *core.Directory, config string,
) (string, error) {
	stockDigest, err := stock.Digest(ctx)
	if err != nil {
		return "", fmt.Errorf("golangci-lint: %w", err)
	}

	lintersDigest, err := linters.Digest(ctx)
	if err != nil {
		return "", fmt.Errorf("linters: %w", err)
	}

	h := sha256.New()
	for _, part := range []string{stockDigest, lintersDigest, config} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// Pinned returns the version of Wolfi's golangci-lint package pinned in
// env.yaml, whose release golangci-lint custom rebuilds, for a module that must
// build against the same one.
func (*GolangciLint) Pinned() (string, error) {
	pinned, err := workspace.Pinned(envFile, wolfios.Setter(binName))
	if err != nil {
		return "", err
	}

	return pinned, nil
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
const linters = "github.com/khrisrichardson/khres/toolchains/golangci/golangci-lint/" +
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
