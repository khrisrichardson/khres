// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package host_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/commandtest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
)

// at returns a runner whose every tool is the binary at name.
func at(name string) host.Runner {
	return host.Runner{Binary: func(context.Context, *cli.Record) (string, error) { return name, nil }}
}

// shell is where POSIX systems keep the shell the cases run.
const shell = "/bin/sh"

// path is where POSIX systems keep the tools a test's shell runs.
const path = "/usr/bin:/bin"

// TestCases checks that the host's runner holds to command's rules, and leaves
// nothing where it ran.
func TestCases(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	t.Setenv(commandtest.Caller, "seen")

	for _, c := range commandtest.Cases() {
		t.Run(c.Name, func(t *testing.T) {
			got, err := at(shell).Run(t.Context(), c.Request)
			for _, wrong := range c.Judge(got, err) {
				t.Error(wrong)
			}

			if left, err := os.ReadDir(scratch); err != nil || len(left) > 0 {
				t.Errorf("it leaves %v, %v", left, err)
			}
		})
	}
}

// TestOutliving checks that a tool is stopped at its limit, and its child with
// it.
func TestOutliving(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "file")
	request := commandtest.Outliving(file)
	start := time.Now()

	_, err := at(shell).Run(t.Context(), request)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want the limit passed", err)
	}

	if took := time.Since(start); took > 5*request.Limit {
		t.Errorf("it ran for %s, with a limit of %s", took, request.Limit)
	}

	still(t, file)
}

// TestLeaving checks that what a tool leaves running ends with it.
func TestLeaving(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "file")
	request := commandtest.Leaving(file)

	if _, err := at(shell).Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}

	still(t, file)
}

// still fails t unless a child wrote to file and no longer does.
func still(t *testing.T, file string) {
	t.Helper()

	size := func() int64 {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}

		return info.Size()
	}

	before := size()
	if before == 0 {
		t.Fatal("the child never ran")
	}

	time.Sleep(10 * commandtest.Pause)

	if after := size(); after != before {
		t.Errorf("the child still runs: it wrote %d bytes after", after-before)
	}
}

// TestCanceled checks that a caller that gives up stops the tool.
func TestCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	request := commandtest.Shell(`exec sleep 30`)
	request.Env = map[string]string{"PATH": path}

	_, err := at(shell).Run(ctx, request)
	if err == nil || !strings.Contains(err.Error(), "it was stopped") {
		t.Errorf("got %v, want it stopped", err)
	}
}

// TestNetworkOpen checks that the host says it can't keep a tool off the
// network, and says nothing when the tool may use it.
func TestNetworkOpen(t *testing.T) {
	t.Parallel()

	for _, may := range []bool{true, false} {
		request := commandtest.Shell(`:`)
		request.Network = may

		got, err := at(shell).Run(t.Context(), request)
		if err != nil {
			t.Fatal(err)
		}

		if got.NetworkOpen == may {
			t.Errorf("the tool may use the network: %v; got open %v", may, got.NetworkOpen)
		}
	}
}

// TestRefused checks what the host alone refuses: a binary it isn't given, or
// not by an absolute path, a tree with a link out of it, and a named pipe.
func TestRefused(t *testing.T) {
	t.Parallel()

	none := host.Runner{Binary: func(context.Context, *cli.Record) (string, error) {
		return "", errors.New("no such form")
	}}
	leads := func(target string) *command.Request {
		request := commandtest.Shell(`:`)
		request.Tree = fstest.MapFS{"out": {Data: []byte(target), Mode: fs.ModeSymlink | 0o777}}

		return request
	}
	pipe := commandtest.Shell(`mkfifo pipe`)
	pipe.Env = map[string]string{"PATH": path}

	for name, tc := range map[string]struct {
		runner  host.Runner
		request *command.Request
		want    string
	}{
		"no binary":          {none, commandtest.Shell(`:`), "no such form"},
		"a name on the PATH": {at("sh"), commandtest.Shell(`:`), "want an absolute path"},
		"a binary not there": {at("/none/sh"), commandtest.Shell(`:`), "could not run: start it"},
		"a link above":       {at(shell), leads("../out"), "leads to no file in it"},
		"a rooted link":      {at(shell), leads("/etc/hosts"), "leads to no file in it"},
		"a tool killed":      {at(shell), commandtest.Shell(`kill -KILL $$`), "it was killed"},
		"a named pipe":       {at(shell), pipe, "pipe is no file"},
	} {
		if _, err := tc.runner.Run(t.Context(), tc.request); err == nil ||
			!strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}

// TestDanglingLink checks that a link to nothing in the tree is no way out.
func TestDanglingLink(t *testing.T) {
	t.Parallel()

	request := commandtest.Shell(`:`)
	request.Tree = fstest.MapFS{"link": {Data: []byte("none"), Mode: fs.ModeSymlink | 0o777}}

	if _, err := at(shell).Run(t.Context(), request); err != nil {
		t.Error(err)
	}
}
