// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger.io/dagger/core"

	"dagger/go-generate/internal/dagger"
	gotool "dagger/go-generate/internal/dagger/clients/golang"
)

// updateScript updates the Go modules, run in the pinned Go container at the
// workspace root.
//
//go:embed update.sh
var updateScript string

// mount is where the workspace is mounted in the Go container.
const mount = "/mnt"

// day is how long a day is, which the release-age floor is counted in.
const day = 24 * time.Hour

// updateFiles is what Update reads, every Go module, and what it writes: each
// module's direct requirements, and what go mod tidy derives from them. It
// follows the network, so no change wakes it.
var updateFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Network:       true,
	Outputs: []declaration.Output{
		{Kind: declaration.Shared, Paths: []string{gomodule.GoMods}, Part: gomodule.GoRequires()},
		{Kind: declaration.Shared, Paths: gomodule.GoModFiles, Part: gomodule.Tidy()},
	},
}

// Update moves every Go module's direct requirements to their newest releases.
//
// A requirement moves only to a version published by the release-age floor's
// cutoff, as releaseAgeDays sets it: a compromised release is usually found and
// pulled within days. dagger.io/dagger moves to the release dagger.toml's
// targetVersion names, and stays where it is when dagger.toml sets none. The
// indirect requirements follow what the direct ones declare. A module's go
// directive is the one
// `decision://a-library-names-the-oldest-go-its-dependencies-allow` calls for.
//
// Its output follows the module proxy, not the tree.
// +generate
// +cache="session"
func (g *GoGenerate) Update(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, updateFiles, &cs, &err)

	source := updateFiles.Source(ws)

	cutoff, err := releasedBefore(time.Now(), g.ReleaseAgeDays)
	if err != nil {
		return nil, err
	}

	mods, err := gomodule.GoModules(ctx, source)
	if err != nil {
		return nil, err
	}

	if len(mods) == 0 {
		return source.Changes(source), nil
	}

	dirs := make([]string, 0, len(mods))
	for _, m := range mods {
		dirs = append(dirs, m.Path)
	}

	sdk, err := targetVersion(ctx, source)
	if err != nil {
		return nil, err
	}

	libraries, err := goLibraries(ctx, source)
	if err != nil {
		return nil, err
	}

	golang := gotool.New()

	toolchain, err := golang.Env().WithExec([]string{"GOVERSION"}).Container().Stdout(ctx)
	if err != nil {
		return nil, err
	}

	floor, err := directive.Floor(strings.TrimSpace(toolchain))
	if err != nil {
		return nil, err
	}

	return golang.Ctr().
		WithDirectory(mount, source).
		WithWorkdir(mount).
		WithEnvVariable("DAGGER_SDK_VERSION", sdk).
		WithEnvVariable("GO_MODULES", strings.Join(dirs, "\n")).
		WithEnvVariable("GO_LIBRARIES", strings.Join(libraries, "\n")).
		WithEnvVariable("GO_LIBRARY_FLOOR", floor).
		WithEnvVariable("RELEASED_BEFORE", cutoff).
		WithNewFile("/usr/local/bin/go-update", updateScript, core.ContainerWithNewFileOpts{
			Permissions: 0o755,
		}).
		WithExec([]string{"go-update"}).
		Directory(mount).
		Changes(source), nil
}

// releasedBefore returns the release-age floor's cutoff for a run at now, as
// RFC 3339: the start of now's day, in UTC, less days, so every run of one day
// has the same cutoff.
func releasedBefore(now time.Time, days int) (string, error) {
	if days < 0 {
		return "", fmt.Errorf("releaseAgeDays is %d: a release's age is not negative", days)
	}

	return now.UTC().Truncate(day).Add(-time.Duration(days) * day).Format(time.RFC3339), nil
}

// targetVersion returns the Dagger release source's dagger.toml generates its
// modules for, or "" when it sets none.
func targetVersion(ctx context.Context, source *dagger.Directory) (string, error) {
	config, err := source.File(declaration.Config).Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	version, err := daggertoml.TargetVersion(config)
	if errors.Is(err, daggertoml.ErrNoTargetVersion) {
		return "", nil
	}

	return version, err
}

// goLibraries returns the directories of source's library modules, the Go
// modules another requires, as the directive package finds them.
func goLibraries(ctx context.Context, source *dagger.Directory) ([]string, error) {
	files, err := attributesdirectory.Authored(ctx, source, gomodule.GoMods)
	if err != nil {
		return nil, err
	}

	mods := make(map[string][]byte, len(files))

	for _, file := range files {
		contents, err := source.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		mods[path.Dir(file)] = []byte(contents)
	}

	return directive.Libraries(mods)
}
