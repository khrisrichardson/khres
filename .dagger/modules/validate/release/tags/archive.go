// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
)

// maxFile bounds a file read from an archive.
const maxFile = 256 << 20

// ErrArchive is why the files of an archive are not those of a commit, whichever it is.
var ErrArchive = errors.New("not an archive of a commit's files")

// Archive is the archive of a release's source, and what its provenance says.
type Archive struct {
	// Commit is the one that provenance signed by who must names.
	Commit string
	// Refused is the rule by which it doesn't count, or empty, and Why says more.
	Refused, Why string
}

// folder is a directory of an archive: what each of its files is to Git, and the
// directories in it, by name.
type folder struct {
	files   map[string]object.TreeEntry
	folders map[string]*folder
}

// Tree returns the name that Git gives the tree of the files in archive, a tar compressed by
// gzip, under the directory prefix. A commit names its tree, so an archive of a commit's
// files has the same one. It fails with ErrArchive for anything that no archive of a commit
// holds, such as a file outside prefix.
func Tree(archive io.Reader, prefix string) (string, error) {
	unzipped, err := gzip.NewReader(archive)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrArchive, err)
	}

	root := &folder{}

	for entries := tar.NewReader(unzipped); ; {
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return root.hash()
		}

		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrArchive, err)
		}

		if header.Typeflag == tar.TypeXGlobalHeader || header.Typeflag == tar.TypeDir {
			continue
		}

		name, ok := strings.CutPrefix(header.Name, prefix+"/")
		if !ok || name != path.Clean(name) || strings.HasPrefix(name, "../") {
			return "", fmt.Errorf("%w: it holds %s", ErrArchive, header.Name)
		}

		entry, err := entryOf(header, entries)
		if err != nil {
			return "", err
		}

		if !root.add(name, entry) {
			return "", fmt.Errorf("%w: it holds %s twice", ErrArchive, header.Name)
		}
	}
}

// entryOf returns what the file of header, with contents, is to Git.
func entryOf(header *tar.Header, contents io.Reader) (entry object.TreeEntry, err error) {
	var holds []byte

	switch header.Typeflag {
	case tar.TypeSymlink:
		entry.Mode, holds = filemode.Symlink, []byte(header.Linkname)
	case tar.TypeReg:
		entry.Mode = filemode.Regular
		if header.Mode&0o100 != 0 {
			entry.Mode = filemode.Executable
		}

		if header.Size > maxFile {
			return entry, fmt.Errorf("%w: %s is too large", ErrArchive, header.Name)
		}

		if holds, err = io.ReadAll(contents); err != nil {
			return entry, fmt.Errorf("%w: %w", ErrArchive, err)
		}
	default:
		return entry, fmt.Errorf("%w: %s is no file", ErrArchive, header.Name)
	}

	entry.Hash = plumbing.ComputeHash(plumbing.BlobObject, holds)

	return entry, nil
}

// add puts entry at name, a path in f, and reports whether nothing was there.
func (f *folder) add(name string, entry object.TreeEntry) bool {
	if f.files == nil {
		f.files, f.folders = map[string]object.TreeEntry{}, map[string]*folder{}
	}

	first, rest, deeper := strings.Cut(name, "/")
	_, isFile := f.files[first]

	if deeper {
		if f.folders[first] == nil {
			f.folders[first] = &folder{}
		}

		return !isFile && f.folders[first].add(rest, entry)
	}

	if isFile || f.folders[first] != nil {
		return false
	}

	entry.Name = first
	f.files[first] = entry

	return true
}

// hash returns the name Git gives the tree of f.
func (f *folder) hash() (string, error) {
	entries := make([]object.TreeEntry, 0, len(f.files)+len(f.folders))
	for _, entry := range f.files {
		entries = append(entries, entry)
	}

	for name, inside := range f.folders {
		tree, err := inside.hash()
		if err != nil {
			return "", err
		}

		entries = append(entries, object.TreeEntry{
			Name: name, Mode: filemode.Dir, Hash: plumbing.NewHash(tree),
		})
	}

	// Git sorts a directory as if a slash ended its name.
	sorted := func(e object.TreeEntry) string {
		if e.Mode == filemode.Dir {
			return e.Name + "/"
		}

		return e.Name
	}

	slices.SortFunc(entries, func(a, b object.TreeEntry) int {
		return cmp.Compare(sorted(a), sorted(b))
	})

	encoded := &plumbing.MemoryObject{}
	if err := (&object.Tree{Entries: entries}).Encode(encoded); err != nil {
		return "", fmt.Errorf("write a tree: %w", err)
	}

	return encoded.Hash().String(), nil
}

// CommitTree returns the name of the tree of commit, which it fetches from the Git
// repository at address. A commit's own name is the hash of what it says, its tree with it,
// so an answer for commit can't name another.
func CommitTree(ctx context.Context, address, commit string) (string, error) {
	store := memory.NewStorage()
	remote := gogit.NewRemote(store, &config.RemoteConfig{Name: "origin", URLs: []string{address}})

	err := remote.FetchContext(ctx, &gogit.FetchOptions{
		Depth: 1, Tags: gogit.NoTags,
		RefSpecs: []config.RefSpec{config.RefSpec(commit + ":refs/heads/fetched")},
	})
	if err != nil {
		return "", fmt.Errorf("fetch %s from %s: %w", commit, address, err)
	}

	fetched, err := object.GetCommit(store, plumbing.NewHash(commit))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", commit, err)
	}

	return fetched.TreeHash.String(), nil
}
