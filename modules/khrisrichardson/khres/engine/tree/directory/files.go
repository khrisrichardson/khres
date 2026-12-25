// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"dagger.io/dagger/core"
)

// Files is a Dagger Directory as an fs.FS, for what reads any tree that way. What
// knows Dagger takes the Directory itself, as command/container does, and reads
// no file of it.
//
// It is exported whole the first time a file is read, since Dagger returns a
// file's contents as text, and says of a symbolic link only that it is one. So
// each file is read as it is, whether it is text or not. Close removes the export.
type Files struct {
	// Directory is the directory it reads.
	Directory *core.Directory

	export func() (string, error)
	// exported is where it was exported to, or "".
	exported *string
}

var _ fs.ReadLinkFS = (*Files)(nil)

// NewFiles returns d as an fs.FS, which reads it with ctx. Its caller closes it.
func NewFiles(ctx context.Context, d *core.Directory) *Files {
	exported := new(string)

	return &Files{Directory: d, exported: exported, export: sync.OnceValues(func() (string, error) {
		dir, err := os.MkdirTemp("", "directory-")
		if err != nil {
			return "", fmt.Errorf("make a directory to export to: %w", err)
		}

		*exported = dir

		if _, err := d.Export(ctx, dir); err != nil {
			return "", fmt.Errorf("export the directory: %w", err)
		}

		return dir, nil
	})}
}

// Open opens the file at name.
func (f *Files) Open(name string) (fs.File, error) {
	files, err := f.files()
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}

	return files.Open(name)
}

// ReadLink returns what the symbolic link at name leads to.
func (f *Files) ReadLink(name string) (string, error) {
	files, err := f.files()
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: err}
	}

	return files.ReadLink(name)
}

// Lstat describes the file at name, and a symbolic link itself.
func (f *Files) Lstat(name string) (fs.FileInfo, error) {
	files, err := f.files()
	if err != nil {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: err}
	}

	return files.Lstat(name)
}

// Close removes what it exported. It can't be read after.
func (f *Files) Close() error {
	if *f.exported == "" {
		return nil
	}

	if err := os.RemoveAll(*f.exported); err != nil {
		return fmt.Errorf("remove the exported directory: %w", err)
	}

	return nil
}

// files returns the export, as an fs.FS.
func (f *Files) files() (fs.ReadLinkFS, error) {
	dir, err := f.export()
	if err != nil {
		return nil, err
	}

	files, ok := os.DirFS(dir).(fs.ReadLinkFS)
	if !ok {
		return nil, errors.New("the host's files say nothing of symbolic links")
	}

	return files, nil
}
