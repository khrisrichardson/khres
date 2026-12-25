// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/install"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// goTool is the name of the go command, and of Wolfi's package of it.
const goTool = "go"

// goRequest returns the request to run the tool named name of module.
func goRequest(module, name string) *command.Request {
	return &command.Request{
		Tool: command.Tool{Module: module, Record: &cli.Record{CLI: cli.CLI{Name: name}}},
		Args: []string{"a", "b"},
		Tree: fstest.MapFS{}, Dir: ".", Limit: time.Minute,
	}
}

// TestRunner checks that the runner runs the Go the workspace pins, with its caches
// where it was told, and no other tool, nor any Go when the workspace pins none.
func TestRunner(t *testing.T) {
	// The tests' Go is a file that holds its package's name: a script, here.
	const (
		name   = "go-1.27"
		script = "#!/bin/sh\necho $GOCACHE $GOMODCACHE $GOPATH $*\n"
	)

	workspace := goWorkspaceOf(t, []string{name}, map[string]string{name: script})
	cache, temporary := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temporary)

	runner, release := install.Runner(workspace, cache)

	got, err := runner.Run(t.Context(), goRequest(goModule, goTool))

	want := cache + "/build " + cache + "/mod " + cache + "/path a b\n"
	if err != nil || got.Stdout != want {
		t.Errorf("got %+v, %v; want it to print %q", got, err, want)
	}

	for module, tool := range map[string]string{goModule: "gofmt", "modules/example/other": goTool} {
		_, err = runner.Run(t.Context(), goRequest(module, tool))
		if err == nil || !strings.Contains(err.Error(), "alone, not "+tool+" of "+module) {
			t.Errorf("%s of %s: got %v, want an error that names it", tool, module, err)
		}
	}

	if err = release(); err != nil {
		t.Error(err)
	}

	left, err := os.ReadDir(temporary)
	if err != nil || len(left) != 0 {
		t.Errorf("releasing it leaves %v, %v; want nothing", left, err)
	}

	runner, release = install.Runner(goWorkspace(t, []string{other}, []string{other}), cache)

	_, err = runner.Run(t.Context(), goRequest(goModule, goTool))
	if err == nil || !strings.Contains(err.Error(), "no module pins") {
		t.Errorf("got %v, want an error that no module pins Go", err)
	}

	if err = release(); err != nil {
		t.Error(err)
	}
}
