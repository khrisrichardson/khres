// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package locked reads the files of a package an apko lock file holds, with no
// apk and nothing installed, so a program can take a tool out of the package a
// module installs it from.
//
// A lock names each package by its URL and checksum. Find returns what it holds
// of one, and Open the package itself. Open refuses one whose bytes are not those
// the lock names, by the checks apk makes: the lock's checksum is of the
// package's control section, which holds the checksum of its data. The files
// are read from the bytes that were checked.
//
// It rests on golang/go/pkg/fetch.
package locked

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"chainguard.dev/apko/pkg/apk/expandapk"
	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

// limit bounds a package as it is downloaded, compressed. The largest a tool
// here is installed from is under 100 MB.
const limit = 1 << 30

// checksumPrefix starts the checksum of a package in a lock: apk's name for a
// SHA-1, in base64.
const checksumPrefix = "Q1"

// Package is the files of a package. Its paths have no leading slash, as those
// of any fs.FS.
type Package struct {
	fs.FS

	expanded *expandapk.APKExpanded
}

// Close releases what p's files are read from.
func (p *Package) Close() error {
	return errors.Join(p.expanded.TarFS.Close(), p.expanded.Close())
}

// private is what a file or a directory Unpack writes may be: its owner's alone.
const private fs.FileMode = 0o700

// Unpack writes the directory from of p, and all below it, to dir, a directory
// that exists. It fails for anything but a file or a directory: a link could
// lead out of either.
func (p *Package) Unpack(from, dir string) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	return fs.WalkDir(p.expanded.TarFS, from, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		at := strings.TrimPrefix(strings.TrimPrefix(name, from), "/")

		switch {
		case at == "" && entry.IsDir():
			return nil
		case entry.IsDir():
			return root.Mkdir(at, private)
		case at == "" || !entry.Type().IsRegular():
			return fmt.Errorf("%s is a %s, want files and directories only", name, entry.Type())
		}

		return p.write(root, name, at)
	})
}

// write writes the file name of p to at in root.
func (p *Package) write(root *os.Root, name, at string) (err error) {
	file, err := p.Open(name)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, file.Close()) }()

	info, err := file.Stat()
	if err != nil {
		return err
	}

	to, err := root.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode()&private)
	if err != nil {
		return err
	}

	_, err = io.Copy(to, file)

	return errors.Join(err, to.Close())
}

// Open returns the package held names. It downloads it with client, or
// fetch.RetryClient when nil, and fails when it is not the one held names.
func Open(ctx context.Context, client *http.Client, held *lock.LockPkg) (*Package, error) {
	body, _, err := fetch.Get(ctx, client, held.URL, nil, limit)
	if err != nil {
		return nil, fmt.Errorf("download the package %s: %w", held.Name, err)
	}

	expanded, err := expandapk.ExpandApk(ctx, bytes.NewReader(body), "")
	if err != nil {
		return nil, fmt.Errorf("read the package %s: %w", held.Name, err)
	}

	p := &Package{FS: expanded.TarFS, expanded: expanded}

	if err := matches(expanded, held.Checksum); err != nil {
		return nil, errors.Join(
			fmt.Errorf("the package at %s is not the one the lock names: %w", held.URL, err),
			p.Close())
	}

	return p, nil
}

// Binary returns the program at file in the package held names, which it gets as
// Open does. It fails when the program needs libraries of its distribution, which
// the system that takes it out of the package may not have.
func Binary(
	ctx context.Context, client *http.Client, held *lock.LockPkg, file string,
) ([]byte, error) {
	p, err := Open(ctx, client, held)
	if err != nil {
		return nil, err
	}

	contents, err := fs.ReadFile(p, strings.TrimPrefix(file, "/"))
	if err = errors.Join(err, p.Close()); err != nil {
		return nil, fmt.Errorf("read %s from the package %s: %w", file, held.Name, err)
	}

	if err := alone(contents); err != nil {
		return nil, fmt.Errorf("%s of the package %s: %w", file, held.Name, err)
	}

	return contents, nil
}

// alone fails unless binary runs with no library of the system's: one that
// names an interpreter is loaded with the libraries it needs.
func alone(binary []byte) error {
	f, err := elf.NewFile(bytes.NewReader(binary))
	if err != nil {
		return fmt.Errorf("read the binary: %w", err)
	}

	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			return errors.New("it is linked with libraries of its distribution, " +
				"which another system may not have")
		}
	}

	return nil
}

// Find returns what contents, an apko lock file, holds of the package name for
// architecture, as apk names one, such as x86_64. It fails when it holds none.
func Find(contents, name, architecture string) (*lock.LockPkg, error) {
	var held lock.Lock
	if err := json.Unmarshal([]byte(contents), &held); err != nil {
		return nil, fmt.Errorf("parse the lock: %w", err)
	}

	for i := range held.Contents.Packages {
		p := &held.Contents.Packages[i]
		if p.Name == name && p.Architecture == architecture {
			return p, nil
		}
	}

	return nil, fmt.Errorf("the lock holds no package %s for %s", name, architecture)
}

// matches fails unless checksum is that of p's control section, and the
// checksum the control section holds is that of its data.
func matches(p *expandapk.APKExpanded, checksum string) error {
	encoded, ok := strings.CutPrefix(checksum, checksumPrefix)
	if !ok {
		return fmt.Errorf("the lock's checksum is %q, want one that starts with %s",
			checksum, checksumPrefix)
	}

	control, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("read the lock's checksum: %w", err)
	}

	if !bytes.Equal(control, p.ControlHash) {
		return fmt.Errorf("its control section has the checksum %s%s, want %s", checksumPrefix,
			base64.StdEncoding.EncodeToString(p.ControlHash), checksum)
	}

	info, err := p.PkgInfo()
	if err != nil {
		return fmt.Errorf("read its control section: %w", err)
	}

	if got := hex.EncodeToString(p.PackageHash); got != info.DataHash {
		return fmt.Errorf("its files have the checksum %s, want %q", got, info.DataHash)
	}

	return nil
}
