// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"dagger/validate/release/tags"
)

// prefix is the directory that the files of an archive are in.
const prefix = "tool-v0.2.0"

// pack returns an archive of entries, each a file of its name without contents of its own.
func pack(t *testing.T, entries ...tar.Header) *bytes.Buffer {
	t.Helper()

	var packed bytes.Buffer

	zipped := gzip.NewWriter(&packed)
	archive := tar.NewWriter(zipped)

	for i := range entries {
		contents := ""
		if entries[i].Typeflag == tar.TypeReg {
			contents = "of " + filepath.Base(entries[i].Name)
			entries[i].Size = int64(len(contents))
		}

		if err := archive.WriteHeader(&entries[i]); err != nil {
			t.Fatal(err)
		}

		if _, err := archive.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}

	if err := errors.Join(archive.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}

	return &packed
}

// file returns the header of a file at name under prefix.
func file(name string, mode int64) tar.Header {
	return tar.Header{Typeflag: tar.TypeReg, Name: prefix + "/" + name, Mode: mode}
}

// commit writes files, by name what each holds, commits them to a new repository with a link
// and a program, and returns the repository's directory and the commit.
func commit(t *testing.T, files ...string) (dir string, made *object.Commit) {
	t.Helper()

	dir = t.TempDir()

	repo, err := gogit.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range files {
		at := filepath.Join(dir, filepath.FromSlash(name))
		mode := os.FileMode(0o600)

		if filepath.Ext(name) == ".sh" {
			mode = 0o700
		}

		if err = errors.Join(os.MkdirAll(filepath.Dir(at), 0o750),
			os.WriteFile(at, []byte("of "+filepath.Base(name)), mode)); err != nil {
			t.Fatal(err)
		}
	}

	if err = os.Symlink("a/b", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	// GitHub, too, gives a commit by its name.
	settings, err := repo.Config()
	if err != nil {
		t.Fatal(err)
	}

	settings.Raw.SetOption("uploadpack", "", "allowAnySHA1InWant", "true")

	if err = repo.SetConfig(settings); err != nil {
		t.Fatal(err)
	}

	tree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	if err = tree.AddGlob("."); err != nil {
		t.Fatal(err)
	}

	name, err := tree.Commit("planted", &gogit.CommitOptions{
		Author: &object.Signature{Name: "nobody"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if made, err = repo.CommitObject(name); err != nil {
		t.Fatal(err)
	}

	return dir, made
}

// a.b and a-b sort around the directory a as a file named a/ would.
func TestTree(t *testing.T) {
	dir, made := commit(t, "a/b", "a/c/run.sh", "a.b", "a-b", "a0")
	link := tar.Header{Typeflag: tar.TypeSymlink, Name: prefix + "/link", Linkname: "a/b"}

	got, err := tags.Tree(pack(t,
		tar.Header{Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": commitA}},
		tar.Header{Typeflag: tar.TypeDir, Name: prefix + "/", Mode: 0o755},
		file("a0", 0o664), file("a-b", 0o654), file("a.b", 0o644), file("a/c/run.sh", 0o775),
		file("a/b", 0o644), link,
	), prefix)
	if err != nil || got != made.TreeHash.String() {
		t.Errorf("Tree = %q, %v, want %s", got, err, made.TreeHash)
	}

	of, err := tags.CommitTree(t.Context(), dir, made.Hash.String())
	if err != nil || of != made.TreeHash.String() {
		t.Errorf("CommitTree = %q, %v, want %s", of, err, made.TreeHash)
	}

	if _, err := tags.CommitTree(t.Context(), dir, commitA); err == nil {
		t.Error("CommitTree gives a tree of a commit that is not there")
	}

	// Each differs from the commit by one thing.
	for name, files := range map[string][]tar.Header{
		"a file more": {
			file("a/b", 0o644), file("a/c/run.sh", 0o755), file("a.b", 0o644), file("a-b", 0o644),
			file("a0", 0o644), link, file("more", 0o644),
		},
		"a program that is none": {
			file("a/b", 0o644), file("a/c/run.sh", 0o644), file("a.b", 0o644), file("a-b", 0o644),
			file("a0", 0o644), link,
		},
		"a link elsewhere": {
			file("a/b", 0o644), file("a/c/run.sh", 0o755), file("a.b", 0o644), file("a-b", 0o644),
			file("a0", 0o644),
			{Typeflag: tar.TypeSymlink, Name: link.Name, Linkname: "a/c"},
		},
	} {
		if got, err := tags.Tree(pack(t, files...), prefix); err != nil ||
			got == made.TreeHash.String() {
			t.Errorf("%s: Tree = %q, %v, want another tree", name, got, err)
		}
	}
}

func TestTreeOfNoCommit(t *testing.T) {
	at := func(name string) tar.Header {
		return tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644}
	}

	for name, c := range map[string]struct {
		archive *bytes.Buffer
		says    string
	}{
		"not compressed": {bytes.NewBufferString("no archive at all"), "gzip"},
		"cut short": {
			bytes.NewBuffer(pack(t, file("a", 0o644)).Bytes()[:60]), "unexpected EOF",
		},
		"another prefix":     {pack(t, at("tool-v0.10.0/a")), "tool-v0.10.0/a"},
		"a file above":       {pack(t, at(prefix+"/../a")), "/../a"},
		"a name with a dot":  {pack(t, at(prefix+"/./a")), "/./a"},
		"a file twice":       {pack(t, file("a", 0o644), file("a", 0o644)), "a twice"},
		"a file and in it":   {pack(t, file("a", 0o644), file("a/b", 0o644)), "a/b twice"},
		"a directory's name": {pack(t, file("a/b", 0o644), file("a", 0o644)), "a twice"},
		"a hard link": {
			pack(t, tar.Header{Typeflag: tar.TypeLink, Name: prefix + "/a", Linkname: prefix + "/b"}),
			"no file",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tags.Tree(c.archive, prefix)
			if !errors.Is(err, tags.ErrArchive) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("Tree = %q, %v, want ErrArchive saying %q", got, err, c.says)
			}
		})
	}
}
