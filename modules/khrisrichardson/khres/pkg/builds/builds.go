// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package builds registers with the engine's discovery the tool modules that
// build their CLI from source, as a collection, each an item a check runs for
// on its own. It is not part of cli, which reads one record and depends on no
// module.
package builds

import (
	"context"
	"fmt"
	"path"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// FromSource are the tool modules that build their CLI from source, each
// keyed by its directory. An item reads the module's record and the env.yaml
// that pins the commit it builds.
const FromSource = "cli:source-builds"

// pinsFile is the file beside a record that pins what the module installs.
const pinsFile = "env.yaml"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: FromSource,
		From:     []string{"**/" + cli.File},
		Within:   []string{"**/" + cli.File, "**/" + pinsFile},
		Items:    fromSource,
	})
}

// fromSource returns the directory of each record of source whose install is
// a build from source, with the files that say what it builds.
func fromSource(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := source.Glob(ctx, "**/"+cli.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", cli.File, err)
	}

	items := map[string][]string{}

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		r, err := cli.Parse(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if r.Install.Source != nil {
			dir := path.Dir(file)
			items[dir] = []string{file, path.Join(dir, pinsFile)}
		}
	}

	return items, nil
}
