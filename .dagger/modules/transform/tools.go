// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	shellscript "github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/transform/internal/dagger"
	controllergen "dagger/transform/internal/dagger/clients/controller-gen"
	"dagger/transform/internal/dagger/clients/gofumpt"
	gotool "dagger/transform/internal/dagger/clients/golang"
	golangcilint "dagger/transform/internal/dagger/clients/golangci-lint"
	"dagger/transform/internal/dagger/clients/prettier"
	"dagger/transform/internal/dagger/clients/shfmt"
	"dagger/transform/internal/dagger/clients/taplo"
)

// updateScript updates every Go module, run in the pinned Go container at the
// workspace root: the newest dependencies the release-age floor admits, and
// the go directive the module's kind calls for.
//
//go:embed update.sh
var updateScript string

const (
	// flagWrite tells a formatter to rewrite the files it is given in place.
	flagWrite = "-w"
	// mount is where the workspace is mounted in a tool's container.
	mount = "/mnt"
	// controllerGenPath is where controller-gen is put on the PATH for go generate.
	controllerGenPath = "/usr/local/bin/controller-gen"
)

// errNoFiles returns why a formatter that found no what fails: this repository
// has files of every kind Format formats, so finding none means that the search
// is broken, and the stale check would pass on files nothing formatted.
func errNoFiles(what string) error {
	return fmt.Errorf("nothing to format, so its search is broken: found no %s", what)
}

// authored runs a formatter over the hand-written files matching glob, and returns
// what it changed in source. It fails when there are none.
func authored(
	ctx context.Context, source *dagger.Directory, glob string,
	format func(files []string) *dagger.Changeset,
) (*dagger.Changeset, error) {
	files, err := attributesdirectory.Authored(ctx, source, glob)
	if err != nil {
		return nil, err
	}

	if len(files) == 0 {
		return nil, errNoFiles("hand-written file that matches " + glob)
	}

	return format(files), nil
}

// gofumptFormat formats every hand-written Go file with gofumpt, the stricter gofmt.
func gofumptFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, module.GoSources, func(files []string) *dagger.Changeset {
		args := append([]string{flagWrite}, files...)

		return gofumpt.New(gofumpt.GofumptOpts{Source: source, Args: args}).Changes()
	})
}

// taploFormat formats every hand-written TOML file.
func taploFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, "**/*.toml", func(files []string) *dagger.Changeset {
		args := append([]string{"--colors", "never", "fmt"}, files...)

		return taplo.New(taplo.TaploOpts{Source: source, Args: args}).Changes()
	})
}

// shfmtFormat formats every hand-written shell script, as shfmt finds them: by
// extension or by shebang.
func shfmtFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	authored, err := attributesdirectory.WithoutGenerated(ctx, source)
	if err != nil {
		return nil, err
	}

	out, err := shfmt.New(shfmt.ShfmtOpts{Source: authored, Args: shellscript.Find()}).Run(ctx)
	if err != nil {
		return nil, fmt.Errorf("find shell scripts: %w", err)
	}

	files := shellscript.Listed(out)

	if len(files) == 0 {
		return nil, errNoFiles("hand-written shell script that shfmt lists")
	}

	return shfmt.New(shfmt.ShfmtOpts{Source: source, Args: append([]string{flagWrite}, files...)}).
		Changes(), nil
}

// prettierFormat formats every hand-written Markdown file.
func prettierFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, "**/*.md", func(files []string) *dagger.Changeset {
		args := append([]string{"--write"}, files...)

		return prettier.New(prettier.PrettierOpts{Source: source, Args: args}).Changes()
	})
}

// golangciFormat applies golangci-lint's formatters to every hand-written Go
// file: gofmt with its rewrite rules, and goimports. It names the files, since
// golangci-lint fmt walks no directory whose name starts with a dot, such as
// .dagger. gofumpt is not among them: golangci-lint gives it no module path,
// so it reads every import of a dagger/<name> module as the standard library.
func golangciFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, module.GoSources, func(files []string) *dagger.Changeset {
		return golangcilint.New(golangcilint.GolangciLintOpts{Source: source}).
			Fmt().WithExec(files).Changes()
	})
}

// goUpdate moves every Go module to its newest dependencies the release-age
// floor admits, and dagger.io/dagger to the release dagger.toml's
// targetVersion names. A library module's go directive starts from the oldest
// supported Go release, while the pinned toolchain is the newest, and go mod
// tidy raises it to the oldest its dependencies allow; every other module's
// names the pinned toolchain.
func goUpdate(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	config, err := source.File("dagger.toml").Contents(ctx)
	if err != nil {
		return nil, err
	}

	sdk, err := daggertoml.TargetVersion(config)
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
		WithEnvVariable("GO_LIBRARIES", strings.Join(libraries, "\n")).
		WithEnvVariable("GO_LIBRARY_FLOOR", floor).
		WithEnvVariable("RELEASED_BEFORE", releasedBefore(time.Now())).
		WithNewFile("/usr/local/bin/go-update", updateScript, dagger.ContainerWithNewFileOpts{
			Permissions: 0o755,
		}).
		WithExec([]string{"go-update"}).
		Directory(mount).
		Changes(source), nil
}

// goLibraries returns the directories of source's library modules, the Go
// modules another requires, as the directive package finds them.
func goLibraries(ctx context.Context, source *dagger.Directory) ([]string, error) {
	files, err := attributesdirectory.Authored(ctx, source, module.GoMods)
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

// crds runs go generate, with the pinned controller-gen on the PATH, in every package
// that has a //go:generate controller-gen directive, in all of them at once.
func crds(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	// Generated code, such as the SDK's copies of a module's sources, holds no
	// directive of its own.
	authored, err := attributesdirectory.WithoutGenerated(ctx, source)
	if err != nil {
		return nil, err
	}

	hits, err := authored.Search(ctx, `^//go:generate controller-gen `, dagger.DirectorySearchOpts{
		Globs: []string{module.GoSources},
	})
	if err != nil {
		return nil, fmt.Errorf("find controller-gen directives: %w", err)
	}

	var packages []string

	for i := range hits {
		file, err := hits[i].FilePath(ctx)
		if err != nil {
			return nil, err
		}

		packages = append(packages, path.Dir(file))
	}

	slices.Sort(packages)
	packages = slices.Compact(packages)

	bin := controllergen.New().Ctr().File("/usr/bin/controller-gen")

	return inParallel(ctx, source, packages, func(
		ctx context.Context, source *dagger.Directory, pkg string,
	) (*dagger.Changeset, error) {
		return gotool.New(gotool.GolangOpts{Source: source}).WithWorkDir(pkg).Ctr().
			WithFile(controllerGenPath, bin).
			WithExec([]string{"go", "generate", "."}).
			Directory(mount).
			Changes(source).
			Sync(ctx)
	})
}
