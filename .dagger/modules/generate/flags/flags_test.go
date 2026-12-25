// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package flags_test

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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"

	"dagger/generate/flags"
)

const release = "v1.2.3"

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

// source gives the release's source: the program alone.
func source(_ context.Context, _ string, program tree.Edit) (fs.FS, error) {
	return fstest.MapFS{program.Path: {Data: []byte(program.Contents)}}, nil
}

// workspace returns a workspace whose modules target the release named by imports,
// the entrypoint's configuration.
func workspace(imports string) tree.Files { return tree.Files{flags.Release: imports} }

// TestEdits checks that the flags are those the program prints, sorted, of the
// release the workspace's modules target, and that Go runs the program it was given.
func TestEdits(t *testing.T) {
	a := &answer{printed: "json\nengine\n"}

	var asked string

	generator := flags.Generator(
		func(ctx context.Context, version string, program tree.Edit) (fs.FS, error) {
			asked = version

			return source(ctx, version, program)
		})

	edits, err := generator.EditsIn(t.Context(), checks.Place{
		Tree: workspace("[imports.Dagger]\ndagger = \"" + release + "\"\n"), Runner: a,
	})
	if err != nil {
		t.Fatal(err)
	}

	if asked != release {
		t.Errorf("asked for the source of %q, want %s", asked, release)
	}

	if len(edits) != 1 || edits[0].Path != flags.File ||
		!strings.Contains(edits[0].Contents, "from Dagger "+release) ||
		!strings.Contains(edits[0].Contents, "\t\"engine\",\n\t\"json\",\n}") {
		t.Errorf("the edits are %v, want %s of %s, with engine and json", edits, flags.File, release)
	}

	if err = a.request.Valid(); err != nil {
		t.Error(err)
	}

	// Its last argument is the directory of the program's one file.
	run := strings.TrimPrefix(slices.Clone(a.request.Args)[len(a.request.Args)-1], "./")
	if _, err = fs.Stat(a.request.Tree, run+"/main.go"); err != nil {
		t.Errorf("Go runs %s, which the source lacks: %v", run, err)
	}
}

// TestEditsFail checks that no file is written when the release is not named, its
// source can't be had, Go could not run, or the program printed no flag.
func TestEditsFail(t *testing.T) {
	broken := errors.New("no network")
	names := "[imports.Dagger]\ndagger = \"" + release + "\"\n"

	for name, tc := range map[string]struct {
		imports string
		runner  answer
		source  flags.Source
	}{
		"no release": {"dang = \"2.1\"\n", answer{printed: "json"}, source},
		"no source": {
			names,
			answer{printed: "json"},
			func(context.Context, string, tree.Edit) (fs.FS, error) { return nil, broken },
		},
		"no Go":   {names, answer{err: broken}, source},
		"no flag": {names, answer{}, source},
	} {
		edits, err := flags.Edits(t.Context(), workspace(tc.imports), &tc.runner, tc.source)
		if err == nil || edits != nil {
			t.Errorf("%s: got %v, %v; want an error", name, edits, err)
		}
	}
}
