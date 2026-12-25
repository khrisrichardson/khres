// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
)

// Runner returns what runs, on the host, the Go that workspace pins, and no other
// tool, as the module that pins it runs it in its container. Go keeps its caches
// below cache, an absolute path, with the checksum database's among them: Go checks
// no new download without a place for it. The caller calls release once it runs no more.
func Runner(workspace tree.Tree, cache string) (runner command.Runner, release func() error) {
	w := &workspaceGo{workspace: workspace}

	return host.Runner{
		Binary: w.binary,
		Places: map[string]string{
			"GOCACHE":    filepath.Join(cache, "build"),
			"GOMODCACHE": filepath.Join(cache, "mod"),
			"GOPATH":     filepath.Join(cache, "path"),
		},
	}, w.close
}

// binary returns the path of the go command, for the tool that is the Go w's
// workspace pins.
func (w *workspaceGo) binary(ctx context.Context, tool *command.Tool) (string, error) {
	held, err := w.find(ctx)
	if err != nil {
		return "", err
	}

	if tool.Module != w.module || tool.Name() != goPackage {
		return "", fmt.Errorf("it runs the Go of %s alone, not %s of %s",
			w.module, tool.Name(), tool.Module)
	}

	return held.command(ctx)
}
