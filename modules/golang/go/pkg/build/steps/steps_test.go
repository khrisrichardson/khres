// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package steps_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build/steps"
)

// TestCommands checks that a command with no floors is only built, that one with
// floors has them all raised first, in a stable order, in one go get that names
// the package too, and that the binary keeps its symbols only when asked to.
func TestCommands(t *testing.T) {
	floors := map[string]string{"example.com/b": "v2.0.0", "example.com/a": "v1.2.0"}

	for want, c := range map[string]steps.Build{
		"go build -trimpath -o /out/binary -ldflags=-s ./cmd/widget": {Package: "./cmd/widget"},
		"go build -trimpath -o /out/binary .":                        {Package: ".", Symbols: true},
		"go get example.com/a@v1.2.0 example.com/b@v2.0.0 .\n" +
			"go build -trimpath -o /out/binary -ldflags=-s .": {Package: ".", Floors: floors},
	} {
		commands := c.Commands("/out/binary")

		lines := make([]string, len(commands))
		for i, command := range commands {
			lines[i] = strings.Join(command, " ")
		}

		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("commands = %q, want %q", got, want)
		}
	}
}

// publish writes the module path at version, with the go.mod mod and code, the
// source of its one package, in its directory in, to proxy, a directory laid
// out as a module proxy.
func publish(t *testing.T, proxy, path, version, mod, in, code string) {
	t.Helper()

	var archive bytes.Buffer

	source := t.TempDir()
	write(t, filepath.Join(source, "go.mod"), mod)
	write(t, filepath.Join(source, in, "x.go"), code)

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

// goIn runs the go command with args in dir, with the modules of proxy, and
// returns what it prints.
func goIn(t *testing.T, dir, proxy string, args ...string) string {
	t.Helper()

	//nolint:gosec // test helper: runs the go command on a temporary module
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = dir

	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-modcacherw", "GOSUMDB=off",
		"GOPROXY=file://"+proxy, "GOMODCACHE="+filepath.Join(proxy, "cache"))

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %q: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

// TestFloorThatNeedsMore checks that the build of a command succeeds when a
// floor raises a module, with no package at its root for go get to load, to a
// version that imports a module it did not before.
func TestFloorThatNeedsMore(t *testing.T) {
	const raised, needed, code = "example.com/raised", "example.com/needed", "package x\n"

	proxy, dir := t.TempDir(), t.TempDir()
	publish(t, proxy, needed, "v1.0.0", "module "+needed+"\n", ".", code)
	publish(t, proxy, raised, "v1.0.0", "module "+raised+"\ngo 1.21\n", "x", code)
	publish(t, proxy, raised, "v1.1.0", "module "+raised+"\ngo 1.21\nrequire "+needed+" v1.0.0\n",
		"x", code+"import _ \""+needed+"\"\n")

	write(t, filepath.Join(dir, "go.mod"),
		"module example.com/main\ngo 1.21\nrequire "+raised+" v1.0.0\n")
	write(t, filepath.Join(dir, "main.go"),
		"package main\n\nimport _ \""+raised+"/x\"\n\nfunc main() {}\n")

	c := steps.Build{Package: ".", Floors: map[string]string{raised: "v1.1.0"}}
	for _, command := range c.Commands(filepath.Join(dir, "binary")) {
		goIn(t, dir, proxy, command[1:]...)
	}
}

// TestFloorOfUnlistedModule checks that a floor raises a module only a
// dependency requires, whether go.mod lists it, as from go 1.17 on, or need
// not, as before that or with no go directive.
func TestFloorOfUnlistedModule(t *testing.T) {
	const (
		deep, direct = "example.com/deep", "example.com/direct"
		low, floor   = "v1.0.0", "v1.1.0"
		code         = "package x\n"
	)

	proxy := t.TempDir()
	publish(t, proxy, deep, low, "module "+deep+"\n", ".", code)
	publish(t, proxy, deep, floor, "module "+deep+"\n", ".", code)
	publish(t, proxy, direct, low, "module "+direct+"\nrequire "+deep+" "+low+"\n", ".", code)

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

		c := steps.Build{Package: ".", Floors: map[string]string{deep: floor}}
		goIn(t, dir, proxy, c.Commands("binary")[0][1:]...)

		got := goIn(t, dir, proxy, "list", "-mod=mod", "-m", "-f", "{{.Version}}", deep)
		if got != floor {
			t.Errorf("%s: the build uses %s %s, want %s", name, deep, got, floor)
		}
	}
}
