// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tree_test

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

func TestContentsOfADirectory(t *testing.T) {
	t.Parallel()

	if _, err := (tree.Files{"a/b": "x"}).Contents(t.Context(), "a"); err == nil {
		t.Error("Contents of a directory = nil error, want one")
	}
}

func TestBadPattern(t *testing.T) {
	t.Parallel()

	files := tree.Files{"a": "x"}

	if _, err := files.Glob(t.Context(), "["); err == nil {
		t.Error("Glob with a malformed pattern = nil error, want one")
	}

	diff := tree.Diff{From: files, To: files}
	if _, err := diff.Changed(t.Context(), []string{"["}, nil); err == nil {
		t.Error("Changed with a malformed pattern = nil error, want one")
	}

	if _, err := diff.Changed(t.Context(), nil, []string{"["}); err == nil {
		t.Error("Changed excluding a malformed pattern = nil error, want one")
	}

	if _, err := files.Matching(t.Context(), []string{"["}); err == nil {
		t.Error("Matching with a malformed pattern = nil error, want one")
	}

	if _, err := (tree.Files{}).Matching(t.Context(), []string{"["}); err == nil {
		t.Error("Matching no file with a malformed pattern = nil error, want one")
	}
}

func TestBeforeAfter(t *testing.T) {
	t.Parallel()

	d := tree.Diff{From: tree.Files{"x": "1"}, To: tree.Files{"x": "2"}}

	before, _ := d.Before().Contents(t.Context(), "x")
	after, _ := d.After().Contents(t.Context(), "x")

	if before != "1" || after != "2" {
		t.Errorf("Before, After = %q, %q; want 1, 2", before, after)
	}
}

// An fs.FS may hold an empty directory, as Dagger's Directory may: it exists,
// globs with a trailing slash, and a change that adds it lists it.
func TestEmptyDirectory(t *testing.T) {
	t.Parallel()

	empty := fstest.MapFS{"e": {Mode: fs.ModeDir}}
	ctx := t.Context()

	if ok, err := (tree.FS{FS: empty}).Exists(ctx, "e"); err != nil || !ok {
		t.Errorf("Exists(e) = %v, %v; want true", ok, err)
	}

	glob, err := tree.FS{FS: empty}.Glob(ctx, "*")
	if err != nil || !slices.Equal(glob, []string{"e/"}) {
		t.Errorf("Glob(*) = %q, %v; want [e/]", glob, err)
	}

	got, err := tree.Diff{From: fstest.MapFS{}, To: empty}.Changed(ctx, nil, nil)
	if err != nil || !slices.Equal(got, []string{"e/"}) {
		t.Errorf("Changed() = %q, %v; want [e/]", got, err)
	}
}

// The pattern of a file's name matches that file alone, whatever the name
// means as a pattern.
func TestExactly(t *testing.T) {
	names := []string{
		"a*.sh", "ab.sh", "a?.sh", "[a]", "a", `a\b`, "!a", "a^b", "a(b)", "a|b", "a+", "aa",
		"x/{a,b}", "x/a", "a$", "a.b", "x/**", "é*", "é",
	}

	files := tree.Files{}
	for _, name := range names {
		files[name] = ""
	}

	for _, name := range names {
		got, err := files.Matching(t.Context(), []string{tree.Exactly(name)})
		if err != nil || !slices.Equal(got, []string{name}) {
			t.Errorf("Exactly(%q) matches %q, %v", name, got, err)
		}

		if got := tree.Plain(tree.Exactly(name)); got != name {
			t.Errorf("Plain(Exactly(%q)) = %q", name, got)
		}

		if got := tree.Unescaped(tree.Exactly(name)); strings.ContainsAny(got, `*?[\`) {
			t.Errorf("Unescaped(Exactly(%q)) = %q, want none of a pattern's characters", name, got)
		}
	}
}

// A file changes when it may now be run, or becomes a symbolic link, and a
// link when it points elsewhere, not when what it points to changes, as Dagger
// reports them. A link to a directory, or to nothing, compares like any other.
func TestChangedModes(t *testing.T) {
	const link = fs.ModeSymlink | 0o777

	from := fstest.MapFS{
		"run": {Mode: 0o644}, "wide": {Mode: 0o600}, "file": {Mode: 0o755},
		"moved": {Data: []byte("dir/x"), Mode: link}, "dir/x": {Data: []byte("1")}, "empty": {},
		"same": {Data: []byte("dir/x"), Mode: link}, "to": {Data: []byte("dir"), Mode: link},
		"dangling": {Data: []byte("nowhere"), Mode: link},
	}
	to := maps.Clone(from)
	to["run"] = &fstest.MapFile{Mode: 0o755}
	to["wide"] = &fstest.MapFile{Mode: 0o644}
	to["file"] = &fstest.MapFile{Data: []byte("empty"), Mode: link}
	to["moved"] = &fstest.MapFile{Data: []byte("dir"), Mode: link}
	to["dir/x"] = &fstest.MapFile{Data: []byte("2")}

	got, err := tree.Diff{From: from, To: to}.Changed(t.Context(), nil, nil)
	if want := []string{"dir/x", "file", "moved", "run"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Changed = %q, %v; want %q", got, err, want)
	}
}
