// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"dagger/shfmt/internal/dagger"
)

// Files returns the shell scripts in source, by path from its root, as shfmt
// -f finds them: by an extension such as .sh or .bash, or by a shebang that
// names a shell, so a script needs no extension to be found. Every module that
// formats or lints shell takes its list from here.
func (m *Shfmt) Files(
	ctx context.Context,
	// The directory to look in.
	source *dagger.Directory,
) ([]string, error) {
	out, err := m.Ctr.
		WithMountedDirectory(mount, source).
		WithWorkdir(mount).
		WithExec([]string{"-f", "."}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("find shell scripts: %w", err)
	}

	var files []string

	for line := range strings.Lines(out) {
		if file := strings.TrimPrefix(strings.TrimSpace(line), "./"); file != "" {
			files = append(files, file)
		}
	}

	return files, nil
}
