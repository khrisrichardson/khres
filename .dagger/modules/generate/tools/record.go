// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// SDK is what a module is written for: the go directive and the
// dagger.io/dagger version its go.mod names.
type SDK struct {
	Go, Version string
}

// RecordOf returns how t was written, from Tool's arguments, its install
// form named when it was asked for by name.
func RecordOf(t *Tool, pkg, name string, named bool) *record.Record {
	r := &record.Record{CLI: record.CLI{
		Repo: strings.TrimPrefix(t.Repo, "https://"), Pkg: pkg, Name: name, About: t.About,
		Env: t.Env, Files: t.Files, Flags: t.FlagTypes,
		DockerConfig: t.DockerConfig,
	}}
	r.Install.Named = named

	switch t.Framework {
	case record.Flag:
		r.Framework.Flag = &record.FlagCLI{
			Args: t.Args, GoRuntime: t.GoRuntime, SilentWhenClean: t.SilentWhenClean,
			Harmless: t.Harmless,
			ExitCodes: record.ExitCodes{
				Findings: t.FindingsExitCodes, Documentation: t.FindingsExitCodesDocumentation,
			},
		}
	case record.Kingpin:
		r.Framework.Kingpin = &record.Subcommands{Depth: t.Depth}
	case record.Kong:
		r.Framework.Kong = &record.Subcommands{Depth: t.Depth}
	default:
		r.Framework.Cobra = &record.Subcommands{Depth: t.Depth}
	}

	switch t.Install {
	case record.InstallSource:
		r.Install.Source = &record.SourceInstall{
			Module: t.Module, Main: t.Pkg, Branch: t.Branch,
			Requires: t.Requires, Floors: t.Floors,
		}
	case record.InstallWolfi:
		r.Install.Wolfi = &record.WolfiInstall{
			Apk: t.Apk, BinPath: t.BinPath, Elsewhere: t.Elsewhere,
		}
	case record.InstallNpm:
		r.Install.Npm = &record.NpmInstall{Package: t.Npm}
	default:
		r.Install.Release = &struct{}{}
	}

	return r
}

// FromRecord returns the tool module r records, all but its pinned versions,
// which pinned.go holds and the pin transformers keep, in the project whose
// directory is project, written for sdk.
func FromRecord(r *record.Record, project string, sdk SDK) (*Tool, error) {
	framework, err := r.Framework.Name()
	if err != nil {
		return nil, err
	}

	install, err := r.Install.Name()
	if err != nil {
		return nil, err
	}

	t, err := Describe(r.CLI.Repo, r.CLI.Pkg, r.CLI.Name, project)
	if err != nil {
		return nil, err
	}

	t.About, t.Env, t.Files = r.CLI.About, r.CLI.Env, r.CLI.Files

	err = errors.Join(record.ValidFlagTypes(r.CLI.Flags), FlagTypesRead(framework, r.CLI.Flags),
		DockerConfigRead(framework, r.CLI.DockerConfig))
	if err != nil {
		return nil, err
	}

	t.FlagTypes, t.DockerConfig = r.CLI.Flags, r.CLI.DockerConfig

	t.Framework, t.Install = framework, install
	switch {
	case r.Framework.Flag != nil:
		f := r.Framework.Flag

		err = f.Valid()
		if err != nil {
			return nil, err
		}

		t.Args, t.GoRuntime, t.SilentWhenClean = f.Args, f.GoRuntime, f.SilentWhenClean
		t.Harmless = f.Harmless
		t.FindingsExitCodes = f.ExitCodes.Findings
		t.FindingsExitCodesDocumentation = f.ExitCodes.Documentation
	case r.Framework.Cobra != nil:
		t.Depth = r.Framework.Cobra.Depth
	case r.Framework.Kong != nil:
		t.Depth = r.Framework.Kong.Depth
	default:
		t.Depth = r.Framework.Kingpin.Depth
	}

	if t.Generator, err = FrameworkGenerator(t.Framework, t.Depth, t.SilentWhenClean); err != nil {
		return nil, err
	}

	t.Go, t.SDK = sdk.Go, sdk.Version

	switch {
	case r.Install.Source != nil:
		s := r.Install.Source
		t.Module, t.Pkg, t.Branch = s.Module, s.Main, s.Branch
		t.Requires, t.Floors = s.Requires, s.Floors
	case r.Install.Wolfi != nil:
		w := r.Install.Wolfi
		t.Apk, t.BinPath, t.Elsewhere = w.Apk, w.BinPath, w.Elsewhere
	case r.Install.Npm != nil:
		t.Npm, t.Bin = r.Install.Npm.Package, NpmBin(r.Install.Npm.Package)
	default:
		t.Release = ReleaseOf(t)
	}

	return t, nil
}

// FlagTypesRead fails when flags set types for a CLI of framework whose
// generator does not read them, as only Cobra's and Kong's do: they would be ignored.
func FlagTypesRead(framework string, flags []record.FlagType) error {
	if len(flags) > 0 && framework != record.Cobra && framework != record.Kong {
		return fmt.Errorf("flags' types are read only for a Cobra or Kong CLI, not %s", framework)
	}

	return nil
}

// DockerConfigRead fails when a CLI of framework is said to read a Docker
// configuration but its module would not take one, as only that of a CLI with
// subcommands does: it would be ignored.
func DockerConfigRead(framework string, config bool) error {
	if config && framework == record.Flag {
		return errors.New("a Docker configuration is taken only for a CLI with subcommands so far")
	}

	return nil
}

// RecordProject returns the directory of the project whose module records
// itself in file: Tool writes a module at cmd/<name> of its project's
// directory.
func RecordProject(file string) string {
	return path.Dir(path.Dir(path.Dir(file)))
}

// ReadRecord returns the record a tool.yaml at file in src holds.
func ReadRecord(ctx context.Context, src tree.Tree, file string) (*record.Record, error) {
	contents, err := src.Contents(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	r, err := record.Parse(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return r, nil
}
