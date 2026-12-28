// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Two modules a new module's template requires: tidying drops the second, and keeps the
// first, which requires a third.
const (
	kept     = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	dropped  = "github.com/khrisrichardson/khres/modules/golang/go/pkg"
	indirect = "example.com/indirect"
)

// tidier is a runner of go mod tidy that notes its requests, and that keeps of a go.mod
// what is no line of dropped's.
type tidier struct {
	requests []*command.Request
	err      error
}

// Run implements command.Runner.
func (r *tidier) Run(_ context.Context, request *command.Request) (*command.Result, error) {
	r.requests = append(r.requests, request)

	mod, err := fs.ReadFile(request.Tree, request.Dir+"/go.mod")
	if err != nil {
		return nil, err
	}

	var out strings.Builder

	for line := range strings.Lines(string(mod)) {
		if !strings.Contains(line, dropped+" ") {
			out.WriteString(line)
		}
	}

	return &command.Result{Edits: tree.Edits{
		tree.Write(request.Dir+"/go.mod", out.String()),
		tree.Write(request.Dir+"/go.sum", "sums\n"),
		tree.Write("elsewhere", ""),
	}}, r.err
}

// newModules returns a workspace with two new tool modules, and what they may require.
func newModules(t *testing.T) fstest.MapFS {
	t.Helper()

	files := fstest.MapFS{}

	for name, contents := range map[string]string{
		Own + "/go.mod": "module dagger/generate\n\ngo " + goVersion + "\n\n" +
			"require dagger.io/dagger " + sdkVersion + "\n",
		"library/outcome/go.mod": "module " + kept + "\n\nrequire " + indirect + " v0.0.0\n",
		"library/go/go.mod":      "module " + dropped + "\n",
		"indirect/go.mod":        "module " + indirect + "\n",
		flagDir + "/tool.yaml":   recorded(t, "lint", record.Flag),
		cobraDir + "/tool.yaml":  recorded(t, "widget", record.Cobra),
	} {
		files[name] = &fstest.MapFile{Data: []byte(contents), Mode: 0o600}
	}

	return files
}

// TestGenerator checks that the generator has Go tidy each new module over the
// workspace with it in it, and that the go.mod it writes replaces what tidying left of
// what it requires, to the end of that chain, and nothing else.
func TestGenerator(t *testing.T) {
	files, runner := newModules(t), &tidier{}

	edits, err := Generator(nil).EditsIn(t.Context(), checks.Place{
		Tree: tree.FS{FS: files}, Runner: runner,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = edits.Valid(); err != nil {
		t.Error(err)
	}

	_, contents := changes(edits)

	if _, ok := contents["elsewhere"]; ok {
		t.Error("the generator writes a file that is not the module's")
	}

	if len(runner.requests) != 2 {
		t.Fatalf("Go ran %d times, want once for each module", len(runner.requests))
	}

	for i, dir := range []string{flagDir, cobraDir} {
		request := runner.requests[i]
		if request.Dir != dir || !slices.Equal(request.Args, []string{"mod", "tidy", "-e"}) {
			t.Errorf("Go ran %q in %s, want go mod tidy -e in %s", request.Args, request.Dir, dir)
		}

		if _, err := fs.Stat(request.Tree, dir+"/main.go"); err != nil {
			t.Errorf("Go ran over a workspace without the module: %v", err)
		}

		before, err := fs.ReadFile(request.Tree, dir+"/go.mod")
		if err != nil || !strings.Contains(string(before), dropped+" => ") {
			t.Errorf("Go tidies a go.mod that does not replace %s: %v\n%s", dropped, err, before)
		}

		tidied(t, dir, contents[dir+"/go.mod"])

		if contents[dir+"/go.sum"] != "sums\n" {
			t.Errorf("%s/go.sum holds %q", dir, contents[dir+"/go.sum"])
		}
	}
}

// tidied fails t unless mod is the go.mod of the new module at dir that tidying leaves.
func tidied(t *testing.T, dir, mod string) {
	t.Helper()

	for _, want := range []string{
		"\ngo " + goVersion + "\n", sdkVersion,
		kept + " => ../../../../../library/outcome\n", indirect + " => ../../../../../indirect\n",
	} {
		if !strings.Contains(mod, want) {
			t.Errorf("%s/go.mod lacks %q:\n%s", dir, want, mod)
		}
	}

	if strings.Contains(mod, dropped) {
		t.Errorf("%s/go.mod still names %s:\n%s", dir, dropped, mod)
	}
}

// TestGeneratorRunsOver checks that Go runs over what the place's own way to edit the
// workspace gives, with each edit made so far, and the module's go.mod.
func TestGeneratorRunsOver(t *testing.T) {
	files, runner := newModules(t), &tidier{}

	var given []fs.FS

	generator := Generator(func(_ context.Context, edits tree.Edits) (fs.FS, error) {
		with, err := edits.Diff(files)
		given = append(given, with.To)

		return with.To, err
	})

	// Contents only: this tree gives no fs.FS.
	source := tree.Files{}
	for name, file := range files {
		source[name] = string(file.Data)
	}

	_, err := generator.EditsIn(t.Context(), checks.Place{Tree: source, Runner: runner})
	if err != nil {
		t.Fatal(err)
	}

	if len(given) != 2 || len(runner.requests) != 2 {
		t.Fatalf("Go ran %d times over %d workspaces, want 2", len(runner.requests), len(given))
	}

	if _, err = fs.Stat(given[1], flagDir+"/go.sum"); err != nil {
		t.Errorf("the second module is tidied without the first: %v", err)
	}
}

// TestGeneratorFails checks that the generator writes nothing when Go could not run, the
// tree gives nothing to run it over, or its own go.mod does not say what to write the
// modules for.
func TestGeneratorFails(t *testing.T) {
	broken := errors.New("no network")
	without := newModules(t)
	delete(without, Own+"/go.mod")

	other := newModules(t)
	other[Own+"/go.mod"] = &fstest.MapFile{Data: []byte("module x\n\ngo " + goVersion + "\n")}

	listed := tree.Files{}
	for name, file := range newModules(t) {
		listed[name] = string(file.Data)
	}

	for name, tc := range map[string]struct {
		files tree.Tree
		err   error
		want  string
	}{
		"no Go":     {tree.FS{FS: newModules(t)}, broken, broken.Error()},
		"no files":  {listed, nil, "no files to run Go over"},
		"no go.mod": {tree.FS{FS: without}, nil, Own + "/go.mod"},
		"no SDK":    {tree.FS{FS: other}, nil, sdkModule},
	} {
		edits, err := Generator(nil).EditsIn(t.Context(), checks.Place{
			Tree: tc.files, Runner: &tidier{err: tc.err},
		})
		if edits != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, %v; want an error that says %q", name, edits, err, tc.want)
		}
	}
}

// TestSDKOf checks what a go.mod gives, and that one without either half gives nothing.
func TestSDKOf(t *testing.T) {
	const require = "require dagger.io/dagger v1.0.0\n"

	got, err := SDKOf("module x\n\ngo " + goVersion + "\n\n" + require)
	if want := (SDK{Go: goVersion, Version: "v1.0.0"}); err != nil || got != want {
		t.Errorf("SDKOf = %+v, %v; want %+v", got, err, want)
	}

	for _, mod := range []string{
		"module x\n\n" + require, "module x\n\ngo " + goVersion + "\n", "module\n",
	} {
		if got, err := SDKOf(mod); err == nil {
			t.Errorf("SDKOf(%q) = %+v, want an error", mod, got)
		}
	}
}
