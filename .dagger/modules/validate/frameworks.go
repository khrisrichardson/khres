// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/validate/internal/dagger"
	gotool "dagger/validate/internal/dagger/clients/golang"
)

// frameworksFiles is what Frameworks reads: each tool module's record, and the
// env.yaml beside it that pins the version whose imports it reads.
var frameworksFiles = declaration.Files{Inputs: []string{"**/" + record.File, "**/env.yaml"}}

// Frameworks fails when a tool module's record names a framework its CLI does not use.
//
// It fails too when it could not read a record or the CLI's imports.
//
// generate tool finds a CLI's framework from what the CLI's own
// packages import, cobra, kingpin or neither, and records it in the module's
// tool.yaml, from which the module's bindings are written. A later release
// can change framework, and the pin transformers move the version the module
// installs without writing it again, so this reads the imports again at the
// version env.yaml pins.
// +check
func (*Validate) Frameworks(ctx context.Context, ws *dagger.Workspace) error {
	src := frameworksFiles.Source(ws)

	return keep(ctx, "validate frameworks", func(run *sarif.Run) error {
		return frameworks(ctx, src, run)
	})
}

// frameworks fills run with each tool module record of src, and each that
// names a framework its CLI does not use, and returns why it could not run, if
// it could not.
func frameworks(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	files, err := src.Glob(ctx, "**/"+record.File)
	if err != nil {
		return fmt.Errorf("find %s files: %w", record.File, err)
	}

	wrong := make([]string, len(files))

	g, ctx := errgroup.WithContext(ctx)
	for i, file := range files {
		g.Go(func() error {
			msg, ferr := framework(ctx, src, file)
			if ferr != nil {
				return fmt.Errorf("%s: %w", file, ferr)
			}

			wrong[i] = msg

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	var found []finding

	for i, msg := range wrong {
		if msg != "" {
			found = append(found, finding{
				file:    files[i],
				message: msg + ": write the module again with generate tool",
			})
		}
	}

	outcome.Reported(run, outcome.KindFile, files...)
	judge(run, "framework-differs", found)

	return nil
}

// framework returns why the record at file in src names the wrong framework, or
// "" when its CLI's own packages import the one it names.
func framework(ctx context.Context, src *dagger.Directory, file string) (string, error) {
	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return "", err
	}

	r, err := record.Parse(contents)
	if err != nil {
		return "", err
	}
	// An npm CLI is not Go, so no Go framework is read from it.
	install, err := r.Install.Name()
	if err != nil || install == record.InstallNpm {
		return "", err
	}

	recorded, err := r.Framework.Name()
	if err != nil {
		return "", err
	}

	env, err := src.File(path.Join(path.Dir(file), "env.yaml")).Contents(ctx)
	if err != nil {
		return "", err
	}

	tree, err := pinnedTree(r, []byte(env))
	if err != nil {
		return "", err
	}

	out, err := gotool.New(gotool.GolangOpts{Source: tree}).
		WithWorkDir(path.Clean(r.CLI.Pkg)).
		WithEnv("GOWORK", "off").
		List().
		WithExec([]string{"-deps", "."}).
		Stdout(ctx)
	if err != nil {
		return "", fmt.Errorf("list the imports of %s: %w", r.CLI.Pkg, err)
	}

	imports, err := golist.OwnImports(out)
	if err != nil {
		return "", fmt.Errorf("read the imports of %s: %w", r.CLI.Pkg, err)
	}

	found, err := record.FrameworkOf(imports)
	if err != nil {
		return "", err
	}

	if found == recorded {
		return "", nil
	}

	return fmt.Sprintf("records %s, but %s imports %s",
		recorded, r.CLI.Pkg, describeFramework(found)), nil
}

// describeFramework says what a CLI whose packages show framework imports.
func describeFramework(framework string) string {
	if framework == record.Flag {
		return "neither cobra nor kingpin"
	}

	return framework
}

// pinnedTree returns the tree of r's repository at the version env, its
// module's env.yaml, pins for the CLI: the commit a source build checks out,
// or the tag of the release or of the Wolfi package's version.
func pinnedTree(r *record.Record, env []byte) (*dagger.Directory, error) {
	ref, commit, err := pinnedRef(r, env)
	if err != nil {
		return nil, err
	}

	repo := core.Git("https://" + r.CLI.Repo)
	if commit {
		return repo.Commit(ref).Tree(), nil
	}

	return repo.Tag(ref).Tree(), nil
}

// pinnedRef returns what env pins r's CLI at: a commit, and true, for a source
// build; otherwise the tag of the release, or the release tag of the version
// of the Wolfi package, as wolfios.ReleaseTag reads it.
func pinnedRef(r *record.Record, env []byte) (ref string, commit bool, err error) {
	install, err := r.Install.Name()
	if err != nil {
		return "", false, err
	}

	switch install {
	case record.InstallSource:
		_, ref, err = pins.PinnedCommit(env, record.SourceSetter("https://"+r.CLI.Repo))

		return ref, true, err
	case record.InstallRelease:
		bin := r.CLI.Name
		if bin == "" {
			bin = path.Base(r.CLI.Pkg)
		}

		release := strings.TrimPrefix(r.CLI.Repo, "github.com/")
		ref, _, err = pins.PinnedDigest(env, record.AssetSetter(release, bin+"-linux-amd64"))

		return ref, false, err
	}

	version, err := pins.Pinned(env, wolfios.Setter(r.Install.Wolfi.Apk))
	if err != nil {
		return "", false, err
	}

	ref, err = wolfios.ReleaseTag(version)

	return ref, false, err
}
