// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package checkout_test

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// interrupted names the checkout that TestInterrupted has its own process
// change, where one is set.
const interrupted = "KHRES_INTERRUPTED_CHECKOUT"

// snapshot returns the working tree of r.
func (r repository) snapshot() fstest.MapFS {
	r.Helper()

	source, err := r.open().WorkingTree()
	if err != nil {
		r.Fatal(err)
	}

	held, ok := source.(fstest.MapFS)
	if !ok {
		r.Fatalf("WorkingTree is a %T", source)
	}

	return held
}

// An applied change leaves the working tree the change is to: contents, modes
// and links, a file in the place of a directory and a directory in the place
// of a file or a link, and no directory a removal empties.
func TestApply(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{
		file: first, script: "", "gone/deep/x": "", "gone/deep/y": "", "kept/x": "", "kept/y": "",
		inner: "", "flat": "", "target/x": "target",
	})
	r.link("target", "swapped")
	r.link(file, pointer)

	from := r.snapshot()
	to := maps.Clone(from)

	for _, name := range []string{"gone/deep/x", "gone/deep/y", "kept/x", inner, "flat", "swapped"} {
		delete(to, name)
	}

	to[file] = &fstest.MapFile{Data: []byte("two\n"), Mode: 0o644}
	to[script] = &fstest.MapFile{Mode: 0o755}
	to["dir"] = &fstest.MapFile{Mode: 0o644}
	to["flat/new/x"] = &fstest.MapFile{Mode: 0o644}
	to["swapped/x"] = &fstest.MapFile{Mode: 0o644}
	to[pointer] = &fstest.MapFile{Data: []byte("nowhere"), Mode: fs.ModeSymlink | 0o777}
	to["linked"] = &fstest.MapFile{Data: []byte("target"), Mode: fs.ModeSymlink | 0o777}

	if err := r.open().Apply(t.Context(), tree.Diff{From: from, To: to}); err != nil {
		t.Fatal(err)
	}

	left, err := tree.Diff{From: to, To: r.snapshot()}.Changed(t.Context(), nil, nil)
	if err != nil || len(left) > 0 {
		t.Errorf("the working tree still differs in %q, %v", left, err)
	}

	if _, err := os.Lstat(filepath.Join(r.dir, "gone")); !os.IsNotExist(err) {
		t.Errorf("Lstat of an emptied directory = %v, want it gone", err)
	}
}

// A file that is not as the change found it is an error that names it, before
// anything is changed.
func TestApplyToAnotherTree(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(repository)
		want string
	}{
		"edited":  {func(r repository) { r.write(0o600, map[string]string{file: "mine"}) }, file},
		"removed": {func(r repository) { r.remove(file) }, file},
		"ignored": {func(r repository) {
			r.write(0o600, map[string]string{ignoring: added, added: "mine"})
		}, added},
		"above": {func(r repository) {
			r.write(0o600, map[string]string{ignoring: "z", "elsewhere/x": ""})
			r.link("elsewhere", "z")
		}, "z"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			r.write(0o600, map[string]string{file: first, "A": ""})

			from := r.snapshot()
			to := maps.Clone(from)
			to["A"] = &fstest.MapFile{Data: []byte("changed"), Mode: 0o644}
			to[file], to[added], to["z/x"] = to["A"], to["A"], to["A"]

			tc.edit(r)

			before := r.snapshot()

			err := r.open().Apply(t.Context(), tree.Diff{From: from, To: to})
			if err == nil || !strings.HasSuffix(err.Error(), ": "+tc.want) {
				t.Errorf("Apply = %v, want an error naming %s", err, tc.want)
			}

			left, err := tree.Diff{From: before, To: r.snapshot()}.Changed(t.Context(), nil, nil)
			if err != nil || len(left) > 0 {
				t.Errorf("Apply changed %q, %v", left, err)
			}
		})
	}
}

// A file that cannot be renamed into place, as over a directory that holds
// files Git ignores, is an error, and leaves nothing beside it.
func TestApplyOverADirectory(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{ignoring: "*.log\n", "taken/x.log": ""})

	from := r.snapshot()
	to := maps.Clone(from)
	to["taken"] = &fstest.MapFile{Mode: 0o644}

	err := r.open().Apply(t.Context(), tree.Diff{From: from, To: to})
	if err == nil || !strings.Contains(err.Error(), "taken") {
		t.Errorf("Apply = %v, want an error naming taken", err)
	}

	left, err := tree.Diff{From: from, To: r.snapshot()}.Changed(t.Context(), nil, nil)
	if err != nil || len(left) > 0 {
		t.Errorf("Apply left %q, %v", left, err)
	}
}

// A write interrupted midway leaves the old file, whole, and nothing beside
// it. A process of its own makes the change, with a limit on the size of a
// file it writes that stops it partway.
func TestInterrupted(t *testing.T) {
	const limit = 1 << 16

	if dir := os.Getenv(interrupted); dir != "" {
		r := repository{T: t, dir: dir}
		from := r.snapshot()
		to := maps.Clone(from)
		to[file] = &fstest.MapFile{Data: make([]byte, 2*limit), Mode: 0o644}

		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE,
			&syscall.Rlimit{Cur: limit, Max: limit}); err != nil {
			t.Fatal(err)
		}

		if err := r.open().Apply(t.Context(), tree.Diff{From: from, To: to}); err != nil {
			t.Fatal(err)
		}

		return
	}

	r := newRepository(t)
	r.write(0o600, map[string]string{file: first})

	//nolint:gosec // runs this test's own binary
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestInterrupted$")
	cmd.Env = os.Environ()
	cmd.Env = append(cmd.Env, interrupted+"="+r.dir)

	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), syscall.EFBIG.Error()) {
		t.Fatalf("Apply = %v, want it stopped partway: %s", err, out)
	}

	after := r.snapshot()
	if got := slices.Sorted(maps.Keys(after)); !slices.Equal(got, []string{file}) {
		t.Errorf("an interrupted write leaves %q, want %s", got, file)
	}

	if got := string(after[file].Data); got != first {
		t.Errorf("an interrupted write leaves %d bytes, want the old file", len(got))
	}
}

// Edits to a working tree are made to it, and Git sees what they name alone.
func TestApplyEdits(t *testing.T) {
	const other = "two\n"

	r := newRepository(t)
	r.write(0o600, map[string]string{file: first, "dir/gone": first, "kept": first})
	r.write(0o700, map[string]string{script: first})
	r.commit()

	from, err := r.open().WorkingTree()
	if err != nil {
		t.Fatal(err)
	}

	change, err := tree.Edits{
		tree.Write(file, other), tree.Write(script, other), tree.Write("kept", first),
		tree.Write("new/file", first), tree.Remove("dir/gone"), tree.Remove("absent"),
	}.Diff(from)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.open().Apply(t.Context(), change); err != nil {
		t.Fatal(err)
	}

	r.git("add", "-A")

	want := []string{"D\tdir/gone", "A\tnew/file", "M\t" + file, "M\t" + script}
	slices.Sort(want)

	status := r.git("diff", "--cached", "--no-renames", "--name-status")
	got := strings.Split(strings.TrimSpace(status), "\n")
	slices.Sort(got)

	if !slices.Equal(got, want) {
		t.Errorf("Git sees %q, want %q", got, want)
	}
}
