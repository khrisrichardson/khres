// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package checkout

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/google/renameio/v2"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The modes Git asks for a file, and for one that may be run, or a directory.
// The machine's umask takes from each.
const (
	reads fs.FileMode = 0o666
	runs  fs.FileMode = 0o777
)

// Apply makes change to the working tree: it removes the files change removes,
// with each directory that leaves empty, and writes those it adds or changes.
// It applies all a tree holds of a file: its contents, whether it may be run,
// as Git sets it, by the machine's umask, and, for a symbolic link, what it
// points to.
//
// Each file is written beside the others and renamed into place, so an
// interrupted Apply leaves every file as it was or as change makes it, never
// half written, though perhaps not all of them changed. One that is killed may
// leave a file it was writing at the root, with a name that starts with a dot.
//
// Before it changes anything, it fails if a file change touches is not as
// change found it, so an edit made since, or a file Git ignores, is not lost.
func (c *Checkout) Apply(ctx context.Context, change tree.Diff) (err error) {
	changed, err := changedFiles(ctx, change)
	if err != nil {
		return err
	}

	err = c.unchanged(ctx, change.From, changed)
	if err != nil {
		return err
	}

	root, err := os.OpenRoot(c.root)
	if err != nil {
		return fmt.Errorf("open the checkout: %w", err)
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	// What is removed goes first: a file may take the place of a directory.
	var written []string

	for _, name := range changed {
		info, err := fs.Lstat(change.To, name)
		if err == nil && !info.IsDir() {
			written = append(written, name)

			continue
		}

		if err == nil || errors.Is(err, fs.ErrNotExist) {
			err = remove(root, name)
		}

		if err != nil {
			return fmt.Errorf("apply the change to %s: %w", name, err)
		}
	}

	for _, name := range written {
		if err := write(root, change.To, name); err != nil {
			return fmt.Errorf("apply the change to %s: %w", name, err)
		}
	}

	return nil
}

// unchanged fails if one of names, or what lies above it, is not in the
// checkout as it is in from.
func (c *Checkout) unchanged(ctx context.Context, from fs.FS, names []string) error {
	was, is := fstest.MapFS{}, fstest.MapFS{}

	for _, name := range names {
		for ; name != "."; name = path.Dir(name) {
			if err := add(was, from, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}

			if !c.within(name) {
				continue
			}

			if err := add(is, c.files(), name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}

	differ, err := changedFiles(ctx, tree.Diff{From: was, To: is})
	if err != nil {
		return err
	}

	if len(differ) > 0 {
		return fmt.Errorf("the change was not made to this working tree, where these differ: %s",
			strings.Join(differ, ", "))
	}

	return nil
}

// changedFiles returns the files, and not the directories, that change changes.
func changedFiles(ctx context.Context, change tree.Diff) ([]string, error) {
	names, err := change.Changed(ctx, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("list the change: %w", err)
	}

	return slices.DeleteFunc(names, func(name string) bool {
		return strings.HasSuffix(name, "/")
	}), nil
}

// remove removes the file at name, and each directory that leaves empty.
func remove(root *os.Root, name string) error {
	if err := root.Remove(name); err != nil {
		return err
	}

	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		left, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			return err
		}

		if len(left) > 0 {
			return nil
		}

		if err := root.Remove(dir); err != nil {
			return err
		}
	}

	return nil
}

// write writes the file at name of source to root, in place of what is there.
func write(root *os.Root, source fs.FS, name string) error {
	if err := root.MkdirAll(path.Dir(name), runs); err != nil {
		return err
	}

	info, err := fs.Lstat(source, name)
	if err != nil {
		return err
	}

	if info.Mode().Type() == fs.ModeSymlink {
		target, linkErr := fs.ReadLink(source, name)
		if linkErr != nil {
			return linkErr
		}

		linkErr = renameio.SymlinkRoot(root, target, name)
		if linkErr != nil {
			return fmt.Errorf("link %s: %w", name, linkErr)
		}

		return nil
	}

	contents, err := fs.ReadFile(source, name)
	if err != nil {
		return err
	}

	mode := reads
	if info.Mode()&ownerRuns != 0 {
		mode = runs
	}

	file, err := renameio.NewPendingFile(name, renameio.WithRoot(root), renameio.WithPermissions(mode))
	if err != nil {
		return fmt.Errorf("prepare %s: %w", name, err)
	}

	if _, err := file.Write(contents); err != nil {
		return errors.Join(err, file.Cleanup())
	}

	if err := file.CloseAtomicallyReplace(); err != nil {
		return errors.Join(err, file.Cleanup())
	}

	return nil
}
