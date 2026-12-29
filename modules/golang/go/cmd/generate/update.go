// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/module"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger.io/dagger/core"

	"dagger/go-generate/internal/dagger"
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
// indirect requirements follow what the direct ones declare. A module that GOPRIVATE of
// update-policy.yaml's env names is asked for at its own host and no public one, or not at
// all when the privateModules setting holds it: it stays at its version then. A module's go
// directive is the one
// `decision://a-library-names-the-oldest-go-its-dependencies-allow` calls for.
//
// With the movedElsewhere setting it moves nothing. It stays the generator that
// go.mod's requirements belong to, which another that raises one past a vulnerability
// needs, so set that rather than skip it.
//
// Its output follows the module proxy, not the tree.
// +generate
// +cache="session"
func (g *GoGenerate) Update(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, updateFiles, &cs, &err)

	if g.MovedElsewhere {
		fmt.Println("nothing moved: the movedElsewhere setting says that something else moves them")

		source := updateFiles.Source(ws)

		return source.Changes(source), nil
	}

	cutoff, err := releasedBefore(time.Now(), g.ReleaseAgeDays)
	if err != nil {
		return nil, err
	}

	return g.updated(ctx, updateFiles.Source(ws), func(ctr *core.Container) *core.Container {
		return ctr.WithEnvVariable("RELEASED_BEFORE", cutoff)
	})
}

// MoveTo moves direct requirements of source's Go modules to the versions given.
//
// Each of moves is a go.mod's directory, a space, and a module path@version, such as
// ". golang.org/x/mod@v0.30.0". Every other direct requirement stays where it is, unless
// one that moves requires it at a newer version. The rest is as update has it: each module
// is tidied and has the go directive its kind calls for, and dagger.io/dagger moves to the
// release dagger.toml's targetVersion names.
// +cache="session"
func (g *GoGenerate) MoveTo(
	ctx context.Context,
	// The workspace, whose Go modules may replace each other with their directories.
	source *dagger.Directory,
	// The requirements that move.
	moves []string,
) (*dagger.Changeset, error) {
	for _, move := range moves {
		if !oneMove.MatchString(move) {
			return nil, fmt.Errorf(
				"%q is not a directory, a space, and a module path@version", move)
		}
	}

	return g.updated(ctx, source, func(ctr *core.Container) *core.Container {
		return ctr.WithNewFile(movesFile, strings.Join(moves, "\n")+"\n").
			WithEnvVariable("GO_MOVES", movesFile)
	})
}

// movesFile is where the Go container has the moves MoveTo is given, and oneMove matches
// one of them.
const movesFile = "/etc/go-moves"

var oneMove = regexp.MustCompile(`^[^\s-]\S* [^\s@-][^\s@]*@v\S+$`)

// updated returns what the update script changes in source, whose Go modules' requirements
// move to the versions choosing has it take.
func (g *GoGenerate) updated(
	ctx context.Context, source *dagger.Directory,
	choosing func(ctr *core.Container) *core.Container,
) (*dagger.Changeset, error) {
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

	with, err := g.toolchain(ctx, source)
	if err != nil {
		return nil, err
	}

	golang := with(nil)

	held, err := g.privatePaths(ctx)
	if err != nil {
		return nil, err
	}

	version, err := golang.Env().WithExec([]string{"GOVERSION"}).Container().Stdout(ctx)
	if err != nil {
		return nil, err
	}

	floor, err := directive.Floor(strings.TrimSpace(version))
	if err != nil {
		return nil, err
	}

	return golang.Ctr().
		With(choosing).
		WithDirectory(mount, source).
		WithWorkdir(mount).
		WithEnvVariable("DAGGER_SDK_VERSION", sdk).
		WithEnvVariable("GO_MODULES", strings.Join(dirs, "\n")).
		WithEnvVariable("GO_LIBRARIES", strings.Join(libraries, "\n")).
		WithEnvVariable("GO_LIBRARY_FLOOR", floor).
		WithEnvVariable("GO_HELD", strings.Join(held, "\n")).
		WithNewFile("/usr/local/bin/go-update", updateScript, core.ContainerWithNewFileOpts{
			Permissions: 0o755,
		}).
		WithExec([]string{"go-update"}).
		Directory(mount).
		Changes(source), nil
}

// privatePaths returns the paths of the modules that PrivateModules holds a version of.
func (g *GoGenerate) privatePaths(ctx context.Context) ([]string, error) {
	if g.PrivateModules == nil {
		return nil, nil
	}

	found, err := g.PrivateModules.Glob(ctx, "**/@v")
	if err != nil {
		return nil, fmt.Errorf("find the private modules: %w", err)
	}

	return heldPaths(found)
}

// heldPaths returns the paths of the modules whose directories of versions are found, as a
// Go module proxy lays them out: example.com/!team/app/@v for example.com/Team/app.
func heldPaths(found []string) ([]string, error) {
	paths := make([]string, 0, len(found))

	for _, dir := range found {
		name, err := module.UnescapePath(path.Dir(strings.Trim(dir, "/")))
		if err != nil {
			return nil, fmt.Errorf("read the private modules: %w", err)
		}

		paths = append(paths, name)
	}

	return paths, nil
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
