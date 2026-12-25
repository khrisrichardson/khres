// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Form is how the host installs the tools of one install form: it returns what
// to install, or an error for a tool it can't.
type Form func(ctx context.Context, tool *command.Tool) (*Install, error)

// Install is a tool's binary, and what tells it from every other.
type Install struct {
	// Key names all the binary is made from, such as the checksum of the package
	// that holds it, so another version of the tool has another key.
	Key string
	// Contents returns the binary.
	Contents func(ctx context.Context) ([]byte, error)
}

// Installer installs tools on the host, each from its record and pins, and
// never from what else the host has. It keeps each binary it installs, so a
// tool is installed once for each move of its pin.
type Installer struct {
	// Cache is the absolute path of the directory it keeps them in, one for each
	// repository, so none changes a tool under another.
	Cache string
	// Forms are the install forms it honors, by their names in a record, such as
	// cli.InstallWolfi.
	Forms map[string]Form
}

// The files of a tool's directory in the cache, beside its binary: the
// binary's SHA-256, in hex.
const digestFile = "sha256"

// The modes of the cache's directories and of a binary in it: only the user who
// installs a tool may read or run it, and no one writes it again.
const (
	privateDir fs.FileMode = 0o700
	runnable   fs.FileMode = 0o500
)

// Binary returns the absolute path of tool's binary, which it installs when the
// cache does not hold it. It fails when the tool's install form is none it
// honors, and when a binary in the cache is no longer the one it installed.
func (i *Installer) Binary(ctx context.Context, tool *command.Tool) (string, error) {
	if !filepath.IsAbs(i.Cache) {
		return "", fmt.Errorf("the cache is %q, want an absolute path", i.Cache)
	}

	name := tool.Name()
	if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) || name == digestFile {
		return "", fmt.Errorf("%q is no name of a tool's binary", name)
	}

	form, err := tool.Record.Install.Name()
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}

	install, ok := i.Forms[form]
	if !ok {
		return "", fmt.Errorf("the host can't install %s, which installs from %s", name, form)
	}

	what, err := install(ctx, tool)
	if err != nil {
		return "", fmt.Errorf("install %s: %w", name, err)
	}

	dir := filepath.Join(i.Cache, name, entry(form, what.Key))

	if _, err = os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		err = keep(ctx, dir, name, what)
	}

	if err != nil {
		return "", fmt.Errorf("install %s: %w", name, err)
	}

	return held(dir, name)
}

// entry returns the name of the directory of a binary made for this platform
// from what key names, by form.
func entry(form, key string) string {
	return digest([]byte(strings.Join([]string{form, runtime.GOOS, runtime.GOARCH, key}, "\x00")))
}

// digest returns the SHA-256 of contents, in hex.
func digest(contents []byte) string {
	sum := sha256.Sum256(contents)

	return hex.EncodeToString(sum[:])
}

// keep writes the binary of what, named name, and its digest to dir. It writes
// them elsewhere and moves them there, so dir is never there without them.
func keep(ctx context.Context, dir, name string, what *Install) (err error) {
	contents, err := what.Contents(ctx)
	if err != nil {
		return err
	}

	above := filepath.Dir(dir)

	err = os.MkdirAll(above, privateDir)
	if err != nil {
		return err
	}

	partial, err := os.MkdirTemp(above, "partial-")
	if err != nil {
		return err
	}

	// Once it is moved, there is nothing to remove.
	defer func() { err = errors.Join(err, os.RemoveAll(partial)) }()

	err = write(partial, name, contents)
	if err != nil {
		return err
	}

	// Another process may have installed it meanwhile, which serves as well.
	if err = os.Rename(partial, dir); errors.Is(err, fs.ErrExist) {
		return nil
	}

	return err
}

// write writes contents, the binary name, and its digest to dir.
func write(dir, name string, contents []byte) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	return errors.Join(
		writeAlone(root, name, contents),
		root.WriteFile(digestFile, []byte(digest(contents)), private),
	)
}

// writeAlone writes contents, the binary name, to root while this process starts
// no other. One started meanwhile would hold the file open to write until it runs
// its own program, and Linux runs no file that is open to write.
func writeAlone(root *os.Root, name string, contents []byte) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	return root.WriteFile(name, contents, runnable)
}

// held returns the path of the binary name in dir, a directory of the cache. It
// fails unless the binary has the digest it was installed with.
func held(dir, name string) (string, error) {
	files := os.DirFS(dir)

	want, err := fs.ReadFile(files, digestFile)
	if err != nil {
		return "", fmt.Errorf("read the cached %s: %w", name, err)
	}

	binary := filepath.Join(dir, name)

	contents, err := fs.ReadFile(files, name)
	if err != nil {
		return "", fmt.Errorf("read the cached %s: %w", name, err)
	}

	if got := digest(contents); got != string(want) {
		return "", fmt.Errorf("%s has the SHA-256 %s, and was installed with %s: "+
			"remove %s to install it again", binary, got, want, dir)
	}

	return binary, nil
}
