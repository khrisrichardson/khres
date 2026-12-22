// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package manifest reads what a Dagger module's manifest, dagger-module.toml,
// says of the module: the name it gives its directory.
//
// Dagger owns the manifest's keys, so each read is lenient and takes only the
// keys it needs.
package manifest

import (
	"context"
	"fmt"
	"path"

	"github.com/pelletier/go-toml/v2"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// File names the file that makes a directory a Dagger module.
const File = "dagger-module.toml"

// Names returns the name each manifest in source gives its directory, by
// directory. Two modules may not share a name, since Dagger imports a module
// as a client by its name alone.
func Names(ctx context.Context, source tree.Tree) (map[string]string, error) {
	files, err := source.Glob(ctx, "**/"+File)
	if err != nil {
		return nil, fmt.Errorf("find modules: %w", err)
	}

	names := map[string]string{}
	dirs := map[string]string{}

	for _, f := range files {
		contents, err := source.Contents(ctx, f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}

		name, err := Name(f, contents)
		if err != nil {
			return nil, err
		}

		dir := path.Dir(f)
		if other, taken := dirs[name]; taken {
			return nil, fmt.Errorf("%s and %s are both named %s", other, dir, name)
		}

		names[dir], dirs[name] = name, dir
	}

	return names, nil
}

// Name returns the name the manifest contents, the file at file, gives its
// module.
func Name(file, contents string) (string, error) {
	var m struct {
		Name string `toml:"name"`
	}

	err := toml.Unmarshal([]byte(contents), &m)
	if err != nil || m.Name == "" {
		return "", fmt.Errorf("%s names no module: %w", file, err)
	}

	return m.Name, nil
}
