// Package main is a Dagger module for npm, the Node.js package manager, on the
// pinned Wolfi image with Node.js from the active LTS line.
//
// It installs npm packages the way this workspace's tools need them: from a
// package.json and package-lock.json that lock every package by its integrity
// hash, with npm ci, never running a package's lifecycle scripts. A tool module
// keeps the two files beside its env.yaml, whose setters name the packages it
// needs; Package writes them for those pins, and Install installs from them.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	pathpkg "path"
	"strings"

	"dagger.io/dagger/core"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/npm/internal/dagger"
	"dagger/npm/internal/dagger/clients/wolfi"
)

// envFile pins the Wolfi Node.js and npm packages, which their setters name.
//
//go:embed env.yaml
var envFile []byte

const (
	// tool is npm's executable, and the name of its cache volume.
	tool = "npm"
	// dir is where a package directory is mounted.
	dir = "/mnt"
	// opt is where Install installs a package.
	opt = "/opt"
)

// flags are the flags every install takes: no lifecycle scripts, and no audit,
// funding or update-notifier requests, whose output is advice and not part of
// the install.
var flags = []string{"--ignore-scripts", "--no-audit", "--no-fund", "--no-update-notifier"}

// Npm runs npm on the pinned Wolfi image.
type Npm struct{}

// Container returns the pinned Wolfi image with the pinned Node.js and npm,
// with npm as its entrypoint and a shared npm cache.
func (*Npm) Container() (*dagger.Container, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}

	return wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		// npm's content-addressed cache is safe for concurrent use, so the
		// volume is not locked.
		WithMountedCache("/root/.npm", core.NewCacheVolume(tool)).
		WithEntrypoint([]string{tool}), nil
}

// Package returns a package.json that depends on exactly the npm packages env,
// a tool module's env.yaml, pins, with the overrides of overrides, and the
// package-lock.json npm resolves for them, without installing anything.
//
// With lock, the package-lock.json written before, npm keeps every version it
// locked that package.json still allows, so the lock moves only when a pin or
// an override does, not whenever the registry publishes a newer release of
// something they depend on.
func (m *Npm) Package(
	ctx context.Context,
	// The tool module's env.yaml, whose ${https://www.npmjs.com/package/<name>}
	// setters name the packages.
	env *dagger.File,
	// The tool module's overrides.json, which Overrides writes: each
	// vulnerable version of a package, as name@version, to the version that
	// replaces it.
	// +optional
	overrides *dagger.File,
	// The package-lock.json Package wrote before, whose versions npm keeps
	// where package.json still allows them.
	// +optional
	lock *dagger.File,
) (*dagger.Directory, error) {
	pins, err := npmPins(ctx, env)
	if err != nil {
		return nil, err
	}

	fields := map[string]any{
		"private":      true,
		"description":  "the npm packages its module's env.yaml pins",
		"dependencies": pins,
	}

	if overrides != nil {
		var replaced map[string]string
		if replaced, err = readOverrides(ctx, overrides); err != nil {
			return nil, err
		}

		if len(replaced) > 0 {
			fields["overrides"] = replaced
		}
	}

	manifest, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return nil, err
	}

	ctr, err := m.Container()
	if err != nil {
		return nil, err
	}

	ctr = ctr.WithNewFile(pathpkg.Join(dir, "package.json"), string(manifest)+"\n")
	if lock != nil {
		ctr = ctr.WithFile(pathpkg.Join(dir, "package-lock.json"), lock)
	}

	return ctr.
		WithWorkdir(dir).
		WithExec(append([]string{"install", "--package-lock-only"}, flags...),
			dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(dir).
		Filter(dagger.DirectoryFilterOpts{Include: []string{"package.json", "package-lock.json"}}), nil
}

// Install installs the packages of a tool module's source, from the package.json
// and package-lock.json Package wrote beside its env.yaml, and returns the image
// with bin, an executable one of them provides, as its entrypoint. It fails when
// package.json does not depend on exactly what env.yaml pins, since the lock
// would install something else, and when an installed package's registry
// signature or provenance does not verify.
func (m *Npm) Install(
	ctx context.Context,
	// The tool module's source: its env.yaml, package.json and package-lock.json.
	source *dagger.Directory,
	// The executable to run, from an installed package's bin.
	bin string,
) (*dagger.Container, error) {
	pins, err := npmPins(ctx, source.File("env.yaml"))
	if err != nil {
		return nil, err
	}

	manifest, err := source.File("package.json").Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read package.json: %w", err)
	}

	var p struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err = json.Unmarshal([]byte(manifest), &p); err != nil {
		return nil, fmt.Errorf("parse package.json: %w", err)
	}

	if !maps.Equal(p.Dependencies, pins) {
		return nil, fmt.Errorf("package.json depends on %v, but env.yaml pins %v: "+
			"run the lock generator of the module that owns it", p.Dependencies, pins)
	}

	ctr, err := m.Container()
	if err != nil {
		return nil, err
	}

	app := pathpkg.Join(opt, bin)

	return ctr.
		WithDirectory(app, source.Filter(dagger.DirectoryFilterOpts{
			Include: []string{"package.json", "package-lock.json"},
		})).
		WithWorkdir(app).
		WithExec(append([]string{"ci", "--omit=dev"}, flags...),
			dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		// Every installed package must carry a valid npm registry signature, and a
		// valid provenance attestation where it publishes one; npm fails otherwise.
		WithExec([]string{"audit", "signatures"}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		WithWorkdir("/").
		WithEntrypoint([]string{pathpkg.Join(app, "node_modules/.bin", bin)}), nil
}

// npmPins returns the npm packages env pins, by name, at their exact versions.
func npmPins(ctx context.Context, env *dagger.File) (map[string]string, error) {
	contents, err := env.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read env.yaml: %w", err)
	}

	pins, err := parseNpmPins([]byte(contents))
	if err != nil {
		return nil, fmt.Errorf("env.yaml: %w", err)
	}

	return pins, nil
}

// npmPackages is an npm package pin's setter up to the package's name, as in
// ${https://www.npmjs.com/package/prettier} or a scoped
// ${https://www.npmjs.com/package/@scope/name}.
const npmPackages = "https://www.npmjs.com/package/"

// errNoNpmPins is parseNpmPins' error for a file that pins no npm package.
var errNoNpmPins = errors.New("pins no npm package")

// parseNpmPins returns the npm packages that env, the contents of an env.yaml,
// pins, as a map of each package's name to its exact version: the setter names
// the package and the version is what the setter writes, read as
// khrespins.Packages reads every kind of package. A setter with a query writes
// another fact of the package and is not a pin.
func parseNpmPins(env []byte) (map[string]string, error) {
	return khrespins.Packages(env, func(setter string) (string, bool, error) {
		name, isNpm := strings.CutPrefix(setter, npmPackages)
		// A setter with a query, such as ?name or ?semver/major, writes
		// another fact of the package, not the version it pins.
		return name, isNpm && !strings.Contains(name, "?"), nil
	}, errNoNpmPins)
}
