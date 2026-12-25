// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package container_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/container"
)

// asking returns a request that says all a runner needs. commandtest has one too,
// but Dagger's SDK gives a module that imports container no package only a test of
// container imports, and then fails to tidy that module.
func asking() *command.Request {
	return &command.Request{
		Tool:  command.Tool{Module: "modules/example/tool", Record: &cli.Record{}},
		Tree:  fstest.MapFS{},
		Dir:   ".",
		Limit: time.Minute,
	}
}

// TestRefused checks what is refused before any container runs: a tree Dagger
// can't be given as it is, one with a link out of it, a request that says too
// little, and a tool the caller has no container for. What runs is held to
// command's rules by validate/commands, which has an engine.
func TestRefused(t *testing.T) {
	t.Parallel()

	none := container.Runner{
		Container: func(context.Context, *command.Tool) (*core.Container, error) {
			return nil, errors.New("no such binding")
		},
	}
	holding := func(name, contents string, mode fs.FileMode) *command.Request {
		request := asking()
		request.Tree = fstest.MapFS{name: {Data: []byte(contents), Mode: mode}}

		return request
	}
	limitless := asking()
	limitless.Limit = 0

	for name, tc := range map[string]struct {
		request *command.Request
		want    string
	}{
		"a file that is no text": {holding("dir/logo.png", "\x89PNG", 0o644), "dir/logo.png is no text"},
		"a named pipe":           {holding("pipe", "", fs.ModeNamedPipe), "pipe is no file"},
		"a link above": {
			holding("dir/out", "../../out", fs.ModeSymlink), "dir/out leads out of it, to ../../out",
		},
		"a rooted link":     {holding("out", "/etc/hosts", fs.ModeSymlink), "out leads out of it"},
		"no time limit":     {limitless, "it has no time limit"},
		"no container":      {asking(), "find the tool's container: no such binding"},
		"a link to no file": {holding("link", "none", fs.ModeSymlink), "no such binding"},
		"a link beside":     {holding("dir/link", "../file", fs.ModeSymlink), "no such binding"},
	} {
		if _, err := none.Run(t.Context(), tc.request); err == nil ||
			!strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}
