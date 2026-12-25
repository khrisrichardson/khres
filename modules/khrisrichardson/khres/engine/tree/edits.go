// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tree

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing/fstest"
)

// Edit is one file a generator writes or removes.
type Edit struct {
	// Path is the file's slash-separated path in the tree the edit is to.
	Path string
	// Contents are what the file holds, when it is written.
	Contents string
	// Removed is whether the file is removed, not written.
	Removed bool
}

// Edits are what a generator does to a tree, each file by itself, in any
// order. A generator returns them, and an adapter makes them: Diff to a tree
// read through io/fs, and tree/directory's Edit to Dagger's. Both hold to the
// same rules, which treetest checks:
//
//   - Writing what a file already holds changes nothing, and neither does
//     removing a file that is not there.
//   - A file written keeps whether it may be run. A new one may not.
//   - A directory that a removal leaves empty stays.
//   - An edit reaches the file it names and no other: a change through a
//     symbolic link is refused, and so is one to a directory, though a link is
//     itself removed.
type Edits []Edit

// Write returns the edit that has the file at name hold contents.
func Write(name, contents string) Edit { return Edit{Path: name, Contents: contents} }

// Remove returns the edit that removes the file at name.
func Remove(name string) Edit { return Edit{Path: name, Removed: true} }

// Valid returns an error for each edit whose path is none of a file in a tree,
// as fs.ValidPath says, each that names a file another names, and each whose
// file would lie under another's.
func (e Edits) Valid() error {
	named := map[string]bool{}

	var errs []error

	for i := range e {
		name := e[i].Path

		switch {
		case !fs.ValidPath(name) || name == ".":
			errs = append(errs, fmt.Errorf("edit %q: not the path of a file in the tree", name))
		case named[name]:
			errs = append(errs, fmt.Errorf("edit %s: more than one edit names it", name))
		default:
			named[name] = true
		}
	}

	for _, name := range slices.Sorted(maps.Keys(named)) {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if named[dir] {
				errs = append(errs, fmt.Errorf("edit %s: another edit names %s, a directory above it",
					name, dir))
			}
		}
	}

	return errors.Join(errs...)
}

// Named returns an error unless changed, as Changes lists a change's paths, is
// what e may change: the files it names, and the directories of those it
// writes. An adapter whose own writes follow a symbolic link, or whose removal
// takes a directory, finds it out by this.
func (e Edits) Named(changed []string) error {
	removes := map[string]bool{}
	for i := range e {
		removes[e[i].Path] = e[i].Removed
	}

	for _, name := range changed {
		dir, isDir := strings.CutSuffix(name, "/")
		if !isDir {
			if _, ok := removes[name]; !ok {
				return fmt.Errorf("the edits change %s, which none of them names: "+
					"one is at or under a symbolic link", name)
			}

			continue
		}

		if removes[dir] {
			return notAFile(dir)
		}

		if !slices.ContainsFunc(e, func(edit Edit) bool {
			return !edit.Removed && strings.HasPrefix(edit.Path, name)
		}) {
			return fmt.Errorf("the edits change the directory %s, which none of them writes to", dir)
		}
	}

	return nil
}

// notAFile returns why an edit of the directory at name is refused.
func notAFile(name string) error {
	return fmt.Errorf("edit %s: it is a directory, and an edit names a file", name)
}

// Diff returns the change e makes to from.
func (e Edits) Diff(from fs.FS) (Diff, error) {
	if err := e.Valid(); err != nil {
		return Diff{}, err
	}

	from = open(from)

	to, err := inMemory(from)
	if err != nil {
		return Diff{}, err
	}

	for i := range e {
		if e[i].Removed {
			err = without(to, e[i].Path)
		} else {
			err = with(to, e[i].Path, []byte(e[i].Contents))
		}

		if err != nil {
			return Diff{}, err
		}
	}

	return Diff{From: from, To: to}, nil
}

// without removes the file at name from m, and keeps the directories above it.
func without(m fstest.MapFS, name string) error {
	link, err := above(m, name)
	if err != nil {
		return err
	}

	info, err := m.Lstat(name)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("edit %s: %w", name, err)
	case info.IsDir():
		return notAFile(name)
	case link != "":
		return linked(name, link)
	}

	delete(m, name)

	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if m[dir] == nil {
			m[dir] = &fstest.MapFile{Mode: fs.ModeDir | newDirectory}
		}
	}

	return nil
}

// The modes of a new file and a new directory.
const (
	newFile      fs.FileMode = 0o644
	newDirectory fs.FileMode = 0o755
)

// with has the file at name in m hold contents.
func with(m fstest.MapFS, name string, contents []byte) error {
	if was, err := m.ReadFile(name); err == nil && bytes.Equal(was, contents) {
		return nil
	}

	link, err := above(m, name)
	if err != nil {
		return err
	}

	if link != "" {
		return linked(name, link)
	}

	mode := newFile

	info, err := m.Lstat(name)

	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("edit %s: %w", name, err)
	case info.IsDir():
		return notAFile(name)
	case info.Mode().Type() == fs.ModeSymlink:
		return linked(name, name)
	default:
		mode = info.Mode()
	}

	m[name] = &fstest.MapFile{Data: contents, Mode: mode}

	return nil
}

// above returns the symbolic link in m that name lies under, or "", and fails
// when what is above name is a file.
func above(m fstest.MapFS, name string) (link string, err error) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		info, err := m.Lstat(dir)

		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return "", fmt.Errorf("edit %s: %w", name, err)
		case info.Mode().Type() == fs.ModeSymlink:
			link = dir
		case !info.IsDir():
			return "", fmt.Errorf("edit %s: %s is a file, not a directory", name, dir)
		}
	}

	return link, nil
}

// linked returns why an edit of name is refused for the symbolic link at link.
func linked(name, link string) error {
	return fmt.Errorf("edit %s: %s is a symbolic link, and an edit changes the file it names",
		name, link)
}

// inMemory returns a copy of from: its files, links and directories, which
// share their contents with from when it is in memory already.
func inMemory(from fs.FS) (fstest.MapFS, error) {
	if m, ok := from.(fstest.MapFS); ok {
		return maps.Clone(m), nil
	}

	out := fstest.MapFS{}

	err := fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		file := &fstest.MapFile{Mode: info.Mode(), ModTime: info.ModTime()}

		switch {
		case entry.IsDir():
		case info.Mode().Type() == fs.ModeSymlink:
			target, linkErr := fs.ReadLink(from, name)
			if linkErr != nil {
				return linkErr
			}

			file.Data = []byte(target)
		default:
			if file.Data, err = fs.ReadFile(from, name); err != nil {
				return err
			}
		}

		out[name] = file

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the tree: %w", err)
	}

	return out, nil
}
