// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package builds registers with the engine's discovery the tool modules that
// build their CLI from source, and those that show whether a host installs one
// as its module does, each a collection whose every item a check runs for on
// its own. It is not part of cli, which reads one record and depends on no
// module.
package builds

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// FromSource are the tool modules that build their CLI from source, if only for a
// host Wolfi has no package for, each keyed by its directory. An item reads the
// module's record and the pinned.go that pins the commit it builds.
const FromSource = "cli:source-builds"

// OnHost are the tool modules that show whether a host with no container installs
// a CLI as its module does, each keyed by its directory: every one that installs
// from a Wolfi package, and the first that builds from source. A build takes
// minutes, and all are made by the same steps, so one shows it for them all. An
// item reads the module's record, the pinned.go that pins what it installs, and
// the locks beside it.
const OnHost = "cli:host-installs"

// pinsFile is the file beside a record that pins what the module installs.
const pinsFile = "pinned.go"

// locks are the files beside a record that lock what the module installs.
const locks = "*.lock.json"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: FromSource,
		From:     []string{"**/" + cli.File},
		Within:   []string{"**/" + cli.File, "**/" + pinsFile},
		Items:    fromSource,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: OnHost,
		From:     []string{"**/" + cli.File},
		Within:   []string{"**/" + cli.File, "**/" + pinsFile, "**/" + locks},
		Items:    onHost,
	})
}

// fromSource returns the directory of each record of source whose install is
// a build from source, or has one for other hosts, with the files that say what it builds.
func fromSource(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	found, err := records(ctx, source)
	if err != nil {
		return nil, err
	}

	items := map[string][]string{}

	for dir, r := range found {
		if r.Install.Source != nil || r.Install.Wolfi != nil && r.Install.Wolfi.Elsewhere != nil {
			at := tree.Exactly(dir)
			items[dir] = []string{path.Join(at, cli.File), path.Join(at, pinsFile)}
		}
	}

	return items, nil
}

// onHost returns the directory of each record of source that shows whether a host
// installs a CLI as its module does, with the files that say what it installs.
func onHost(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	found, err := records(ctx, source)
	if err != nil {
		return nil, err
	}

	items, built := map[string][]string{}, false

	for _, dir := range slices.Sorted(maps.Keys(found)) {
		install := found[dir].Install

		if install.Wolfi != nil || install.Source != nil && !built {
			at := tree.Exactly(dir)
			items[dir] = []string{
				path.Join(at, cli.File), path.Join(at, pinsFile), path.Join(at, locks),
			}
		}

		built = built || install.Source != nil
	}

	return items, nil
}

// records returns each record of source by its directory.
func records(ctx context.Context, source tree.Tree) (map[string]*cli.Record, error) {
	files, err := source.Glob(ctx, "**/"+cli.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", cli.File, err)
	}

	out := make(map[string]*cli.Record, len(files))

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		if out[path.Dir(file)], err = cli.Parse(contents); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	return out, nil
}
