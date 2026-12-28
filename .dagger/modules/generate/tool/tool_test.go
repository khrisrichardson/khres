// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tool

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/installs"
	"dagger/generate/tools"
)

// Fixture values the tests share: an example CLI, not a real one, the
// branch a branch module follows, and the tag of a release.
const (
	widget     = "widget"
	mainBranch = "main"
	newTag     = "v1.0.0"
)

// widgetDir is where the example's module goes.
const widgetDir = branchProject + "/cmd/widget"

// answers returns the answers for the example: a cobra CLI whose package Wolfi has
// when wolfi is set, and which publishes no release of its own that qualifies.
func answers(wolfi bool) *Answers {
	no := func(context.Context, *tools.Tool) error { return installs.ErrUnqualified }

	return &Answers{
		Source: func(_ context.Context, t *tools.Tool, _, branch, _ string) error {
			t.Ref, t.Commit = newTag, strings.Repeat("a", 40)
			t.Module, t.Pkg = ".", "./cmd/widget"

			if branch != "" {
				t.Ref = branch
			}

			return nil
		},
		Framework: func(context.Context, *tools.Tool) (string, error) { return record.Cobra, nil },
		Qualify: map[string]func(context.Context, *tools.Tool) error{
			record.InstallWolfi: func(ctx context.Context, t *tools.Tool) error {
				if !wolfi {
					return no(ctx, t)
				}

				t.Apk, t.ApkVersion, t.BinPath = widget, "1.0.0-r0", "/usr/bin/widget"

				return nil
			},
			record.InstallRelease: no,
		},
		WolfiLatest: func(context.Context, string) (string, error) { return "2.0.0-r0", nil },
		NpmLatest:   func(context.Context, string, string) (string, error) { return "3.0.0", nil },
	}
}

// asked returns the request for the example's module.
func asked(change func(r *Request)) *Request {
	r := &Request{
		Repo: "github.com/example/widget", Package: "cmd/widget", Project: branchProject,
		Depth: 3, Install: InstallAuto,
	}
	if change != nil {
		change(r)
	}

	return r
}

// TestEdits checks what each kind of module starts from: its record names how it is
// installed, its pinned.go pins that, only one that installs Wolfi packages gets a lock
// of them, and only a branch gets a Transformer.
func TestEdits(t *testing.T) {
	const transformers = branchProject + "/" + transformersFile

	for name, tc := range map[string]struct {
		request *Request
		wolfi   bool
		install string            // the form its record names
		pins    string            // what its pinned.go pins it at
		also    map[string]string // what else is written, by path, and a part of it
	}{
		"from Wolfi": {asked(nil), true, record.InstallWolfi, "1.0.0-r0", map[string]string{
			widgetDir + "/" + lockFile: noLock,
		}},
		"from source": {asked(nil), false, record.InstallSource, newTag + "@sha1:aaaa", nil},
		"from npm": {asked(func(r *Request) {
			r.Package, r.Install, r.NpmPackage = ".", record.InstallNpm, "@example/widget"
		}), false, record.InstallNpm, "3.0.0", nil},
		"from a branch": {asked(func(r *Request) {
			r.Branch, r.TransformerFile = mainBranch, transformersFile
		}), true, record.InstallSource, mainBranch + "@sha1:aaaa", map[string]string{
			transformers: "https://github.com/example/widget.git",
		}},
	} {
		edits, err := Edits(t.Context(), tree.Files{}, tools.SDK{}, tc.request, answers(tc.wolfi))
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		want := map[string]string{
			widgetDir + "/" + record.File:      "\n  " + tc.install + ":",
			widgetDir + "/" + khrespins.GoFile: tc.pins,
		}
		maps.Copy(want, tc.also)

		for _, e := range edits {
			part, ok := want[e.Path]
			if !ok || !strings.Contains(e.Contents, part) {
				t.Errorf("%s: wrote %s\n%s\nwant %q in it", name, e.Path, e.Contents, part)
			}

			delete(want, e.Path)
		}

		if len(want) > 0 {
			t.Errorf("%s: did not write %v", name, want)
		}
	}
}

// TestEditsFail checks that nothing is written over a module that is there, or under
// a name that is taken, or when a form can't be checked, which is no reason to build
// from source instead.
func TestEditsFail(t *testing.T) {
	broken := errors.New("no network")
	unchecked := answers(true)
	unchecked.Qualify[record.InstallWolfi] = func(context.Context, *tools.Tool) error { return broken }

	for name, tc := range map[string]struct {
		files   tree.Files
		answers *Answers
		want    string
	}{
		"its directory is taken": {
			tree.Files{widgetDir + "/tool.yaml": ""}, answers(true), "already exists",
		},
		"its name is taken": {
			tree.Files{"modules/other/dagger-module.toml": "name = \"widget\"\n"},
			answers(true),
			"already named",
		},
		"a form can't be checked": {tree.Files{}, unchecked, broken.Error()},
	} {
		edits, err := Edits(t.Context(), tc.files, tools.SDK{}, asked(nil), tc.answers)
		if edits != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, %v; want an error with %q", name, edits, err, tc.want)
		}
	}
}

func TestParseEnv(t *testing.T) {
	got, err := parseEnv([]string{"A=1", "B=x=y", "C="})
	if want := map[string]string{"A": "1", "B": "x=y", "C": ""}; err != nil || !maps.Equal(got, want) {
		t.Errorf("parseEnv = %v, %v; want %v", got, err, want)
	}

	if got, err := parseEnv(nil); len(got) != 0 || err != nil {
		t.Errorf("parseEnv(nil) = %v, %v; want none", got, err)
	}

	for _, bad := range [][]string{{"A"}, {"=1"}, {"A=1", "A=2"}} {
		if _, err := parseEnv(bad); err == nil {
			t.Errorf("parseEnv(%q) gave no error", bad)
		}
	}
}
