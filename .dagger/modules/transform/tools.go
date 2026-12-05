// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"fmt"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/daggertoml"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/transform/internal/dagger"
	controllergen "dagger/transform/internal/dagger/clients/controller-gen"
	"dagger/transform/internal/dagger/clients/gofumpt"
	gotool "dagger/transform/internal/dagger/clients/golang"
	golangcilint "dagger/transform/internal/dagger/clients/golangci-lint"
	"dagger/transform/internal/dagger/clients/govulncheck"
	"dagger/transform/internal/dagger/clients/prettier"
	"dagger/transform/internal/dagger/clients/shfmt"
	"dagger/transform/internal/dagger/clients/taplo"
)

// updateScript updates every Go module, run in the pinned Go container at the
// workspace root: go fix, the newest dependencies, and a go directive matching the
// toolchain that builds the module.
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

// authored runs a formatter over the hand-written files matching glob, and returns
// what it changed in source.
func authored(
	ctx context.Context, source *dagger.Directory, glob string,
	format func(files []string) *dagger.Directory,
) (*dagger.Changeset, error) {
	files, err := workspace.Authored(ctx, source, glob)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return source.Changes(source), nil
	}
	return format(files).Changes(source), nil
}

// gofumptFormat formats every hand-written Go file with gofumpt, the stricter gofmt.
func gofumptFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, workspace.GoSources, func(files []string) *dagger.Directory {
		args := append([]string{flagWrite}, files...)
		return gofumpt.New(gofumpt.GofumptOpts{Source: source, Args: args}).Directory()
	})
}

// taploFormat formats every hand-written TOML file.
func taploFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, "**/*.toml", func(files []string) *dagger.Directory {
		args := append([]string{"--colors", "never", "fmt"}, files...)
		return taplo.New(taplo.TaploOpts{Source: source, Args: args}).Directory()
	})
}

// shfmtFormat formats every hand-written shell script, as shfmt finds them: by
// extension or by shebang.
func shfmtFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	authored, err := workspace.WithoutGenerated(ctx, source)
	if err != nil {
		return nil, err
	}
	files, err := shfmt.New().Files(ctx, authored)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return source.Changes(source), nil
	}
	return shfmt.New(shfmt.ShfmtOpts{Source: source, Args: append([]string{flagWrite}, files...)}).
		Directory().Changes(source), nil
}

// prettierFormat formats every hand-written Markdown file.
func prettierFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, "**/*.md", func(files []string) *dagger.Directory {
		args := append([]string{"--write"}, files...)
		return prettier.New(prettier.PrettierOpts{Source: source, Args: args}).Directory()
	})
}

// golangciFormat applies golangci-lint's formatters to every hand-written Go
// file: gofmt with its rewrite rules, and goimports. It names the files, since
// golangci-lint fmt walks no directory whose name starts with a dot, such as
// .dagger. gofumpt is not among them: golangci-lint gives it no module path,
// so it reads every import of a dagger/<name> module as the standard library.
func golangciFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	return authored(ctx, source, workspace.GoSources, func(files []string) *dagger.Directory {
		return golangcilint.New(golangcilint.GolangciLintOpts{Source: source}).
			Fmt().WithExec(files).Directory()
	})
}

// goUpdate runs go fix and moves every Go module to its newest dependencies, and
// dagger.io/dagger to the release dagger.toml's targetVersion names.
func goUpdate(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	config, err := source.File("dagger.toml").Contents(ctx)
	if err != nil {
		return nil, err
	}
	sdk, err := daggertoml.TargetVersion(config)
	if err != nil {
		return nil, err
	}
	return gotool.New().Ctr().
		WithDirectory(mount, source).
		WithWorkdir(mount).
		WithEnvVariable("DAGGER_SDK_VERSION", sdk).
		WithNewFile("/usr/local/bin/go-update", updateScript, dagger.ContainerWithNewFileOpts{
			Permissions: 0o755,
		}).
		WithExec([]string{"go-update"}).
		Directory(mount).
		Changes(source), nil
}

// vulnFix upgrades, in every Go module, each dependency that carries a vulnerability
// the module's code reaches to the version that fixes it.
func vulnFix(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	mods, err := workspace.GoModules(ctx, source)
	if err != nil {
		return nil, err
	}
	return workspace.EachChange(ctx, source, mods,
		func(ctx context.Context, t workspace.GoModule) (*dagger.Changeset, error) {
			// govulncheck -json exits zero with findings, so an error is a failure to
			// scan, which must not read as a module with nothing to fix.
			scanner := govulncheck.New(govulncheck.GovulncheckOpts{Source: source, Path: t.Path})
			upgrades, err := scanner.Upgrades(ctx)
			if err != nil {
				return nil, fmt.Errorf("govulncheck: %w", err)
			}
			if len(upgrades) == 0 {
				return source.Changes(source), nil
			}
			goIn := func(dir *dagger.Directory) *gotool.Golang {
				return gotool.New(gotool.GolangOpts{Source: dir}).WithWorkDir(t.Path)
			}
			fixed := goIn(source).Get().WithExec(upgrades).Directory()
			return goIn(fixed).Mod().Tidy().Directory().Changes(source), nil
		})
}

// crds runs go generate, with the pinned controller-gen on the PATH, in every package
// that has a //go:generate controller-gen directive, in all of them at once.
func crds(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	// Generated code, such as the SDK's copies of a module's sources, holds no
	// directive of its own.
	authored, err := workspace.WithoutGenerated(ctx, source)
	if err != nil {
		return nil, err
	}
	hits, err := authored.Search(ctx, `^//go:generate controller-gen `, dagger.DirectorySearchOpts{
		Globs: []string{workspace.GoSources},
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
