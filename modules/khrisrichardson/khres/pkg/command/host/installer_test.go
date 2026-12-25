// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package host_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/commandtest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
)

// greet is the name of the tool the tests install.
const greet = "greet"

// greets is a tool that says which version of itself it is.
const greets = "#!/bin/sh\necho "

// source is a form's one tool: its key, and what it installs, which counts how
// often it is asked for.
type source struct {
	key, contents string
	fails         error
	made          atomic.Int64
	// meet, when set, holds each install until as many as it counts are made.
	meet *sync.WaitGroup
}

// form returns s as an install form.
func (s *source) form(context.Context, *command.Tool) (*host.Install, error) {
	return &host.Install{Key: s.key, Contents: func(context.Context) ([]byte, error) {
		s.made.Add(1)

		if s.meet != nil {
			s.meet.Done()
			s.meet.Wait()
		}

		return []byte(s.contents), s.fails
	}}, nil
}

// installer returns an installer with a new cache, that honors only Wolfi's
// form, as s.
func installer(t *testing.T, s *source) *host.Installer {
	t.Helper()

	return &host.Installer{
		Cache: filepath.Join(t.TempDir(), "cache"),
		Forms: map[string]host.Form{cli.InstallWolfi: s.form},
	}
}

// tool returns the tool named name that installs as install says.
func tool(name string, install cli.Install) *command.Tool {
	return &command.Tool{Record: &cli.Record{CLI: cli.CLI{Pkg: "cmd/" + name}, Install: install}}
}

// wolfi is an install from a Wolfi package.
var wolfi = cli.Install{Wolfi: &cli.WolfiInstall{}}

// TestInstaller checks that a tool installs once for each key, and runs.
func TestInstaller(t *testing.T) {
	t.Parallel()

	const first = "one"

	s := &source{}
	i := installer(t, s)
	request := commandtest.Shell("")
	request.Tool = *tool(greet, wolfi)

	for _, want := range []struct {
		key, prints string
		made        int64
	}{{"1", first, 1}, {"1", first, 1}, {"2", "two", 2}, {"1", first, 2}} {
		s.key, s.contents = want.key, greets+want.prints+"\n"

		got, err := host.Runner{Binary: i.Binary}.Run(t.Context(), request)
		if err != nil {
			t.Fatal(err)
		}

		if got.Stdout != want.prints+"\n" || s.made.Load() != want.made {
			t.Errorf("key %s prints %q, installed %d times; want %q, %d",
				want.key, got.Stdout, s.made.Load(), want.prints, want.made)
		}
	}
}

// TestInstallerRunsAtOnce checks that a tool runs as soon as it is installed, while
// others install and run: a process started as a binary is written must not hold it
// open, since Linux runs no file that is open to write.
func TestInstallerRunsAtOnce(t *testing.T) {
	t.Parallel()

	const atOnce, each = 8, 50

	var wait sync.WaitGroup

	for range atOnce {
		wait.Go(func() {
			for n := range each {
				i := installer(t, &source{key: strconv.Itoa(n), contents: greets})
				request := commandtest.Shell("")
				request.Tool = *tool(greet, wolfi)

				if _, err := (host.Runner{Binary: i.Binary}).Run(t.Context(), request); err != nil {
					t.Error(err)

					return
				}
			}
		})
	}

	wait.Wait()
}

// TestInstallerAtOnce checks that installs of one tool, none of which finds
// another's, all give it, and leave nothing else.
func TestInstallerAtOnce(t *testing.T) {
	t.Parallel()

	const installs = 20

	var (
		meet, wait sync.WaitGroup
		paths      sync.Map
	)

	meet.Add(installs)

	i := installer(t, &source{contents: greets, meet: &meet})

	for range installs {
		wait.Go(func() {
			path, err := i.Binary(t.Context(), tool(greet, wolfi))
			if err != nil {
				t.Error(err)
			}

			paths.Store(path, true)
		})
	}

	wait.Wait()

	count := 0

	paths.Range(func(any, any) bool {
		count++

		return true
	})

	if count != 1 {
		t.Errorf("it gives %d paths, want one", count)
	}

	left, err := filepath.Glob(filepath.Join(i.Cache, greet, "partial-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("it leaves %v, %v", left, err)
	}
}

// TestInstallerChanged checks that a binary changed in the cache is not run.
func TestInstallerChanged(t *testing.T) {
	t.Parallel()

	i := installer(t, &source{contents: greets})

	path, err := i.Binary(t.Context(), tool(greet, wolfi))
	if err != nil {
		t.Fatal(err)
	}

	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // G306: a tool in place of the one installed, which runs
	if err = os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err = i.Binary(t.Context(), tool(greet, wolfi)); err == nil ||
		!strings.Contains(err.Error(), "to install it again") {
		t.Errorf("got %v, want the changed binary refused", err)
	}
}

// TestInstallerRefuses checks what it installs no tool for, and that a failed
// install leaves nothing a later one takes for a tool.
func TestInstallerRefuses(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		tool  *command.Tool
		fails error
		want  string
	}{
		"a form it does not honor": {
			tool(greet, cli.Install{Npm: &cli.NpmInstall{}}), nil,
			"can't install greet, which installs from npm",
		},
		"no form":            {tool(greet, cli.Install{}), nil, "want one of"},
		"a name of a parent": {tool("x/..", wolfi), nil, "no name of a tool's binary"},
		"the digest's name":  {tool("sha256", wolfi), nil, "no name of a tool's binary"},
		"a failed install":   {tool(greet, wolfi), errors.New("no network"), "install greet: no network"},
	} {
		i := installer(t, &source{fails: tc.fails})
		for range 2 {
			path, err := i.Binary(t.Context(), tc.tool)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s: got %q, %v; want %q", name, path, err, tc.want)
			}
		}
	}

	relative := host.Installer{Cache: "cache"}
	if _, err := relative.Binary(t.Context(), tool(greet, wolfi)); err == nil ||
		!strings.Contains(err.Error(), "want an absolute path") {
		t.Errorf("got %v, want a cache by a relative path refused", err)
	}
}
