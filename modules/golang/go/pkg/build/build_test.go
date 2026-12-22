// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

// TestCommands checks that a command with no floors is only built, that one with
// floors has them all raised first, in one go get, in a stable order, and that
// the binary keeps its symbols only when asked to.
func TestCommands(t *testing.T) {
	floors := map[string]string{"example.com/b": "v2.0.0", "example.com/a": "v1.2.0"}

	for want, c := range map[string]Command{
		"go build -o /out/binary -ldflags=-s ./cmd/widget": {Package: "./cmd/widget"},
		"go build -o /out/binary .":                        {Package: ".", Symbols: true},
		"go get example.com/a@v1.2.0 example.com/b@v2.0.0\n" +
			"go build -o /out/binary -ldflags=-s .": {Package: ".", Floors: floors},
	} {
		commands := c.commands()

		lines := make([]string, len(commands))
		for i, command := range commands {
			lines[i] = strings.Join(command, " ")
		}

		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("commands = %q, want %q", got, want)
		}
	}
}

// publish writes the module path at version, with the go.mod mod, to proxy, a
// directory laid out as a module proxy.
func publish(t *testing.T, proxy, path, version, mod string) {
	t.Helper()

	var archive bytes.Buffer

	source := t.TempDir()
	write(t, filepath.Join(source, "go.mod"), mod)
	write(t, filepath.Join(source, "x.go"), "package "+filepath.Base(path)+"\n")

	err := zip.CreateFromDir(&archive, module.Version{Path: path, Version: version}, source)
	if err != nil {
		t.Fatal(err)
	}

	for name, contents := range map[string]string{
		".info": `{"Version":"` + version + `"}`, ".mod": mod, ".zip": archive.String(),
	} {
		write(t, filepath.Join(proxy, path, "@v", version+name), contents)
	}
}

// write writes contents to the file at, and the directories above it.
func write(t *testing.T, at, contents string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestFloorOfUnlistedModule checks that a floor raises a module only a
// dependency requires, whether go.mod lists it, as from go 1.17 on, or need
// not, as before that or with no go directive.
func TestFloorOfUnlistedModule(t *testing.T) {
	const deep, direct, low, floor = "example.com/deep", "example.com/direct", "v1.0.0", "v1.1.0"

	proxy := t.TempDir()
	publish(t, proxy, deep, low, "module "+deep+"\n")
	publish(t, proxy, deep, floor, "module "+deep+"\n")
	publish(t, proxy, direct, low, "module "+direct+"\nrequire "+deep+" "+low+"\n")

	for name, directive := range map[string]string{
		"go 1.16":         "go 1.16\n",
		"no go directive": "",
		"go 1.17":         "go 1.17\nrequire " + deep + " " + low + " // indirect\n",
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "go.mod"),
			"module example.com/main\n"+directive+"require "+direct+" "+low+"\n")
		write(t, filepath.Join(dir, "main.go"),
			"package main\n\nimport _ \""+direct+"\"\n\nfunc main() {}\n")

		run := func(args ...string) string {
			//nolint:gosec // test helper: runs the go command on a temporary module
			cmd := exec.CommandContext(t.Context(), "go", args...)
			cmd.Dir = dir

			cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-modcacherw", "GOSUMDB=off",
				"GOPROXY=file://"+proxy, "GOMODCACHE="+filepath.Join(proxy, "cache"))

			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: go %q: %v\n%s", name, args, err, out)
			}

			return strings.TrimSpace(string(out))
		}

		c := Command{Package: ".", Floors: map[string]string{deep: floor}}
		run(c.commands()[0][1:]...)

		got := run("list", "-mod=mod", "-m", "-f", "{{.Version}}", deep)
		if got != floor {
			t.Errorf("%s: the build uses %s %s, want %s", name, deep, got, floor)
		}
	}
}
