// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/install"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
)

// The tool the tests build, and its pin.
const (
	module  = "modules/example/tool/cmd/tool"
	repo    = "github.com/example/tool"
	purl    = "pkg:github/example/tool"
	tag     = "v1.2.3"
	pinned  = "e3d06c54f00dd1d4a29d4d3a4d0b1d8b5e1c2a3b"
	version = "tool/version.txt"
	envFile = module + "/env.yaml"
)

// pin is the tool's env.yaml, which pins it at commit.
func pin(commit string) string {
	const setter = "https://" + repo + ".git"

	return "TOOL: " + tag + "@sha1:" + commit + " # pin: " + purl +
		" # kpt-set: ${" + setter + "}@sha1:${" + setter + "?ref/hash/string}\n"
}

// tool returns the tool, whose build changes sets.
func tool(changes func(r *cli.Record)) *command.Tool {
	r := &cli.Record{
		CLI: cli.CLI{Repo: repo, Pkg: "tool", Files: map[string]string{
			version: "built from {tag} at {commit:8}",
		}},
		Install: cli.Install{Source: &cli.SourceInstall{Module: "tool", Main: "."}},
	}
	if changes != nil {
		changes(r)
	}

	return &command.Tool{Module: module, Record: r}
}

// source is what the tests' repository holds: a tool that embeds a file its
// build writes, and code that breaks a build which takes the host's settings.
func source() map[string]string {
	return map[string]string{
		"tool/go.mod": "module " + repo + "/tool\n\ngo 1.21\n",
		"tool/version.go": "package main\n\nimport _ \"embed\"\n\n" +
			"//go:embed version.txt\nvar version string\n",
		"tool/main.go": "package main\n\nfunc main() { println(version) }\n",
		"tool/host.go": "//go:build host\n\npackage main\n\nvar version = broken\n",
		version:        "not written",
	}
}

// builder returns a Source that builds files with the Go of the tests, and
// notes in fetched each commit it is asked for.
func builder(t *testing.T, files map[string]string, fetched *[]string) *install.Source {
	t.Helper()

	return &install.Source{
		Workspace: tree.Files{envFile: pin(pinned)},
		Toolchain: install.Toolchain{Key: "go", Go: func(context.Context) (string, error) {
			return exec.LookPath("go")
		}},
		Fetch: func(_ context.Context, url, commit, dir string) error {
			*fetched = append(*fetched, url+"@"+commit)

			return write(dir, files)
		},
	}
}

// write writes files to dir.
func write(dir string, files map[string]string) error {
	for name, contents := range files {
		at := filepath.Join(dir, filepath.FromSlash(name))

		err := os.MkdirAll(filepath.Dir(at), 0o700)
		if err != nil {
			return err
		}

		err = os.WriteFile(at, []byte(contents), 0o600)
		if err != nil {
			return err
		}
	}

	return nil
}

// binary returns the binary s installs of made.
func binary(t *testing.T, s *install.Source, made *command.Tool) ([]byte, error) {
	t.Helper()

	i := host.Installer{
		Cache: t.TempDir(), Forms: map[string]host.Form{cli.InstallSource: s.Form},
	}

	at, err := i.Binary(t.Context(), made)
	if err != nil {
		return nil, err
	}

	return os.ReadFile(filepath.Clean(at))
}

// goPin returns a Go file that pins the tool at pinned, marked as.
func goPin(as string) string {
	return "package main\n\nconst toolPin = \"" + tag + "@sha1:" + pinned + "\" // pin: " + as + "\n"
}

// TestFormGoPin checks that a tool whose module pins it in Go, with a path in its
// repository or without, is the one the same pin in YAML makes, and that a pin of
// a directory below the module's is not the module's.
func TestFormGoPin(t *testing.T) {
	t.Parallel()

	key := func(files tree.Files) string {
		s := builder(t, nil, nil)
		s.Workspace = files

		made, err := s.Form(t.Context(), tool(nil))
		if err != nil {
			t.Fatal(err)
		}

		return made.Key
	}

	want := key(tree.Files{envFile: pin(pinned)})

	for what, files := range map[string]tree.Files{
		"in Go":       {module + "/pinned.go": goPin(purl)},
		"with a path": {module + "/pinned.go": goPin(purl + "#cmd/tool")},
		"with another below": {
			envFile: pin(pinned), module + "/below/pinned.go": goPin(purl),
		},
	} {
		if got := key(files); got != want {
			t.Errorf("%s: got the key %s, want %s", what, got, want)
		}
	}
}

// TestForm checks that a tool is built from the commit its module pins, with the
// files its record writes, the same each time and whatever the host's Go
// settings are, and that nothing of where it was built is in it.
func TestForm(t *testing.T) {
	var fetched []string

	s := builder(t, source(), &fetched)

	first, err := binary(t, s, tool(nil))
	if err != nil {
		t.Fatal(err)
	}

	if want := "built from " + tag + " at " + pinned[:8]; !bytes.Contains(first, []byte(want)) {
		t.Errorf("the binary does not hold %q", want)
	}

	if bytes.Contains(first, []byte(os.TempDir()+"/source-")) {
		t.Error("the binary holds the path it was built at")
	}

	t.Setenv("GOFLAGS", "-tags=host")

	again, err := binary(t, s, tool(nil))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(first, again) {
		t.Error("a second build gives another binary")
	}

	want := "https://" + repo + "@" + pinned
	if len(fetched) != 2 || fetched[0] != want || fetched[1] != want {
		t.Errorf("fetched %q, want %q twice", fetched, want)
	}
}

// TestKey checks that whatever changes the binary changes the key it is kept by.
func TestKey(t *testing.T) {
	keyOf := func(s *install.Source, made *command.Tool) string {
		t.Helper()

		i, err := s.Form(t.Context(), made)
		if err != nil {
			t.Fatal(err)
		}

		return i.Key
	}

	moved, other := builder(t, nil, nil), builder(t, nil, nil)
	moved.Workspace = tree.Files{envFile: pin(strings.Repeat("a", len(pinned)))}
	other.Toolchain.Key = "another go"

	s := builder(t, nil, nil)
	seen := map[string]string{keyOf(s, tool(nil)): "the tool"}

	for what, key := range map[string]string{
		"a moved pin": keyOf(moved, tool(nil)),
		"another Go":  keyOf(other, tool(nil)),
		"another file": keyOf(s, tool(func(r *cli.Record) {
			r.CLI.Files[version] = "{tag}"
		})),
		"another repository": keyOf(repository(t), tool(func(r *cli.Record) { r.CLI.Repo += "s" })),
		"another module":     keyOf(s, tool(func(r *cli.Record) { r.Install.Source.Module = "." })),
		"another package":    keyOf(s, tool(func(r *cli.Record) { r.Install.Source.Main = "./x" })),
		"a floor": keyOf(s, tool(func(r *cli.Record) {
			r.Install.Source.Floors = map[string]string{"example.com/x": tag}
		})),
	} {
		if as, ok := seen[key]; ok {
			t.Errorf("%s has the key of %s", what, as)
		}

		seen[key] = what
	}
}

// repository returns a Source whose pin is of a second repository.
func repository(t *testing.T) *install.Source {
	t.Helper()

	s := builder(t, nil, nil)
	s.Workspace = tree.Files{envFile: strings.NewReplacer(
		repo, repo+"s", purl, purl+"s").Replace(pin(pinned))}

	return s
}

// TestFormRefuses checks what it installs no tool from.
func TestFormRefuses(t *testing.T) {
	broken := source()
	broken["tool/main.go"] = "package main\n\nfunc main() { missing() }\n"

	for what, tc := range map[string]struct {
		files   map[string]string
		changes func(r *cli.Record)
		setup   func(s *install.Source)
		want    string
	}{
		"code that does not build": {files: broken, want: "undefined: missing"},
		"no pin": {
			setup: func(s *install.Source) { s.Workspace = tree.Files{envFile: "TOOL: v1\n"} },
			want:  "pins 0 commits",
		},
		"two pins": {
			setup: func(s *install.Source) {
				s.Workspace = tree.Files{envFile: pin(pinned), module + "/pinned.go": goPin(purl)}
			},
			want: "pins 2 commits",
		},
		"a pin that names no commit": {
			setup: func(s *install.Source) {
				s.Workspace = tree.Files{envFile: "TOOL: " + tag + " # pin: " + purl + "\n"}
			},
			want: "pins 0 commits",
		},
		"no Go": {
			setup: func(s *install.Source) { s.Toolchain = install.Toolchain{} },
			want:  "no Go toolchain",
		},
		"a module outside the source": {
			files:   source(),
			changes: func(r *cli.Record) { r.Install.Source.Module = "../.." },
			want:    "no directory of the source",
		},
		"a file outside the source": {
			files:   source(),
			changes: func(r *cli.Record) { r.CLI.Files = map[string]string{"../../x": ""} },
			want:    "escapes",
		},
	} {
		var fetched []string

		s := builder(t, tc.files, &fetched)
		if tc.setup != nil {
			tc.setup(s)
		}

		_, err := binary(t, s, tool(tc.changes))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", what, err, tc.want)
		}
	}
}
