// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package framework_test

import (
	"context"
	"errors"
	"maps"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"

	// host's own tests import it, and Dagger's SDK, which tidies this module with
	// them, gives it only the packages this module imports.
	_ "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/commandtest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"

	"dagger/generate/framework"
	"dagger/generate/toolchain"
)

// repository returns the files of a repository whose CLI is built in the
// directory tool, and keeps its commands in a module of their own beside it.
// commands is the file that imports a framework.
func repository(commands string) fstest.MapFS {
	files := fstest.MapFS{}

	for name, contents := range map[string]string{
		"tool/go.mod": "module example.com/tool\n\ngo 1.21\n\n" +
			"require (\n\texample.com/commands v0.0.0\n\tgithub.com/spf13/cobra v0.0.0\n" +
			"\texample.com/library v0.0.0\n)\n\n" +
			"replace (\n\texample.com/commands => ../commands\n" +
			"\tgithub.com/spf13/cobra => ../cobra\n\texample.com/library => ../library\n)\n",
		"tool/cmd/tool/main.go": "package main\n\nimport \"example.com/commands\"\n\n" +
			"func main() { commands.Run() }\n",
		"commands/go.mod":      "module example.com/commands\n\ngo 1.21\n",
		"commands/commands.go": commands,
		"cobra/go.mod":         "module github.com/spf13/cobra\n\ngo 1.21\n",
		"cobra/cobra.go":       "package cobra\n\nfunc Run() {}\n",
		"library/go.mod":       "module example.com/library\n\ngo 1.21\n",
		"library/library.go":   "package library\n\nfunc Run() {}\n",
	} {
		files[name] = &fstest.MapFile{Data: []byte(contents), Mode: 0o600}
	}

	return files
}

// importing returns the commands of a CLI that imports the package at path, named
// name.
func importing(path, name string) string {
	return "package commands\n\nimport \"" + path + "\"\n\nfunc Run() { " + name + ".Run() }\n"
}

// onHost returns a runner of the tests' own Go on the host, with caches of its own.
func onHost(t *testing.T) command.Runner {
	t.Helper()

	return host.Runner{
		Binary: func(_ context.Context, tool *command.Tool) (string, error) {
			if tool.Module != toolchain.Go().Module {
				return "", errors.New("it is not Go")
			}

			return exec.LookPath(tool.Name())
		},
		Places: map[string]string{"GOCACHE": t.TempDir(), "GOMODCACHE": t.TempDir()},
	}
}

// TestFind checks that Go, run on the host, tells a CLI's framework from what the
// modules of its own repository import, whatever the host's Go settings are and
// whatever a vendor directory holds.
func TestFind(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=vendor")

	runner := onHost(t)
	vendored := repository(importing("github.com/spf13/cobra", "cobra"))
	vendored["tool/vendor/modules.txt"] = &fstest.MapFile{
		Data: []byte("# example.com/other v1.0.0\n"), Mode: 0o600,
	}

	for name, tc := range map[string]struct {
		files fstest.MapFS
		want  string
	}{
		"cobra":            {repository(importing("github.com/spf13/cobra", "cobra")), cli.Cobra},
		"no framework":     {repository(importing("example.com/library", "library")), cli.Flag},
		"a vendored cobra": {vendored, cli.Cobra},
	} {
		got, err := framework.Find(t.Context(), runner, tc.files, "tool", "./cmd/tool")
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, tc.want)
		}
	}
}

// TestFindFails checks that a CLI Go can't list has no framework, and an error: one
// whose go.mod leaves out a module it needs, and a pattern that names no package,
// which Go only warns of.
func TestFindFails(t *testing.T) {
	runner := onHost(t)
	untidy := repository(importing("github.com/spf13/pflag", "pflag"))
	untidy["tool/docs/tool.md"] = &fstest.MapFile{Data: []byte("# tool\n"), Mode: 0o600}

	for name, tc := range map[string]struct{ pkg, want string }{
		"an untidy go.mod": {"./cmd/tool", "github.com/spf13/pflag"},
		"no such package":  {"./cmd/other", "cmd/other"},
		"nothing matched":  {"./docs/...", "no import"},
	} {
		got, err := framework.Find(t.Context(), runner, untidy, "tool", tc.pkg)
		if got != "" || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %q, %v; want an error with %q", name, got, err, tc.want)
		}
	}
}

// answer is a runner that notes the request it is given and answers with printed.
type answer struct {
	request *command.Request
	printed string
	err     error
}

// Run implements command.Runner.
func (a *answer) Run(_ context.Context, request *command.Request) (*command.Result, error) {
	a.request = request

	return &command.Result{Stdout: a.printed}, a.err
}

// TestFindRequest checks that the request states each Go setting that can change
// the answer, so no place Go runs in decides one, and leaves where Go keeps its
// caches to the runner.
func TestFindRequest(t *testing.T) {
	a := &answer{printed: `{"Module":{"Main":true},"Imports":["github.com/spf13/cobra"]}`}

	got, err := framework.Find(t.Context(), a, fstest.MapFS{}, ".", "./cmd/tool")
	if err != nil || got != cli.Cobra {
		t.Fatalf("got %q, %v; want %q", got, err, cli.Cobra)
	}

	want := map[string]string{
		"CGO_ENABLED": "0", "GOENV": "off", "GOFLAGS": "-mod=readonly",
		"GOPROXY": "https://proxy.golang.org", "GOTOOLCHAIN": "local", "GOWORK": "off",
	}
	if !maps.Equal(a.request.Env, want) {
		t.Errorf("Go's variables are %v, want %v", a.request.Env, want)
	}

	if err := a.request.Valid(); err != nil {
		t.Error(err)
	}
}

// TestFindUnread checks that Find fails, and names no framework, when Go could not
// run, printed what can't be read, or named two frameworks.
func TestFindUnread(t *testing.T) {
	for name, a := range map[string]*answer{
		"could not run": {err: errors.New("no Go")},
		"unreadable":    {printed: "{"},
		"a dependency's import alone": {
			printed: `{"Module":{"Path":"example.com/x"},"Imports":["github.com/spf13/cobra"]}`,
		},
		"two frameworks": {printed: `{"Module":{"Main":true},"Imports":` +
			`["github.com/spf13/cobra","github.com/alecthomas/kingpin/v2"]}`},
	} {
		got, err := framework.Find(t.Context(), a, fstest.MapFS{}, ".", ".")
		if got != "" || err == nil {
			t.Errorf("%s: got %q, %v; want an error", name, got, err)
		}
	}
}
