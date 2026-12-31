// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package install installs on the host, with no container, the tools whose
// modules build them from source: the commit the module pins, with the go
// commands the module builds it with, so the binary is the one the module runs.
//
// It is a Go module of its own, so what only reads Go code does not depend on
// what fetches a repository.
//
// It rests on the build's steps, the pins, and the host's runner.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build/steps"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Toolchain is the Go that builds the tools. The one a tool's module builds it
// with makes the module's binary; another makes another.
type Toolchain struct {
	// Key names it, such as the checksum of the package that holds it.
	Key string
	// Go returns the absolute path of its go command.
	Go func(ctx context.Context) (string, error)
}

// Source builds tools from the source their modules pin.
type Source struct {
	// Workspace holds the pins.
	Workspace tree.Tree
	// Toolchain builds them.
	Toolchain Toolchain
	// Fetch writes the files of commit, an object ID of the Git repository at
	// url, to the empty directory dir. It is Commit when nil.
	Fetch func(ctx context.Context, url, commit, dir string) error
}

// build is the build of one tool.
type build struct {
	url, commit string
	// module is the directory of the go.mod it is built in.
	module string
	files  map[string]string
	steps  steps.Build
}

// Form is the install form of s for a host.Installer, by its name in a record,
// cli.InstallSource.
func (s *Source) Form(ctx context.Context, tool *command.Tool) (*host.Install, error) {
	b, err := s.buildOf(ctx, tool)
	if err != nil {
		return nil, err
	}

	return &host.Install{
		Key:      b.key(s.Toolchain.Key),
		Contents: func(ctx context.Context) ([]byte, error) { return s.run(ctx, b) },
	}, nil
}

// buildOf returns the build tool's record and pins ask for.
func (s *Source) buildOf(ctx context.Context, tool *command.Tool) (*build, error) {
	from := tool.Record.Install.Source
	if from == nil {
		return nil, errors.New("its record names no source")
	}

	if s.Toolchain.Key == "" || s.Toolchain.Go == nil {
		return nil, errors.New("there is no Go toolchain to build it with")
	}

	url := "https://" + tool.Record.CLI.Repo

	tag, commit, err := pinnedCommit(ctx, s.Workspace, tool.Module, url)
	if err != nil {
		return nil, err
	}

	files := make(map[string]string, len(tool.Record.CLI.Files))
	for name, contents := range tool.Record.CLI.Files {
		files[name] = cli.SourceFile(contents, tag, commit)
	}

	return &build{
		url: url, commit: commit, module: from.Module, files: files,
		steps: steps.Build{Package: from.Main, Floors: from.Raised()},
	}, nil
}

// pinnedCommit returns the tag or branch of the Git repository at url that module,
// a directory of workspace, pins, and the commit beside it. The marker may name a
// path in the repository, as that of a tool built from it does. It fails when
// module pins none, or several.
func pinnedCommit(
	ctx context.Context, workspace tree.Tree, module, url string,
) (tag, commit string, err error) {
	want, err := khrespins.Purl(url + ".git")
	if err != nil {
		return "", "", err
	}

	if want, err = marker.Canonical(want); err != nil {
		return "", "", err
	}

	marked, err := khrespins.MarkedIn(ctx, workspace, module)
	if err != nil {
		return "", "", err
	}

	found := 0

	for i := range marked {
		of, _, _ := strings.Cut(marked[i].Purl, "#")
		if at, ok := marked[i].TagCommit(); ok && of == want {
			tag, commit = marked[i].Version, at
			found++
		}
	}

	if found != 1 {
		return "", "", fmt.Errorf("%s pins %d commits of %s: want one, marked %s",
			module, found, url, marker.Key.Comment(want))
	}

	return tag, commit, nil
}

// key returns all that b's binary is made from, each part quoted so no two
// builds share a key. with is the key of the Go that builds it.
func (b *build) key(with string) string {
	parts := []string{with, b.url, b.commit, b.module}
	for _, name := range slices.Sorted(maps.Keys(b.files)) {
		parts = append(parts, name, b.files[name])
	}

	for _, command := range b.steps.Commands("") {
		parts = append(parts, command...)
	}

	return fmt.Sprintf("%q", parts)
}

// run fetches b's source, builds it, and returns the binary.
func (s *Source) run(ctx context.Context, b *build) (binary []byte, err error) {
	goCommand, err := s.Toolchain.Go(ctx)
	if err != nil {
		return nil, fmt.Errorf("get Go: %w", err)
	}

	work, err := os.MkdirTemp("", "source-")
	if err != nil {
		return nil, err
	}

	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()

	source := filepath.Join(work, "source")

	err = os.Mkdir(source, private)
	if err != nil {
		return nil, err
	}

	fetch := s.Fetch
	if fetch == nil {
		fetch = Commit
	}

	err = fetch(ctx, b.url, b.commit, source)
	if err != nil {
		return nil, fmt.Errorf("fetch %s at %s: %w", b.url, b.commit, err)
	}

	root, err := os.OpenRoot(work)
	if err != nil {
		return nil, err
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	err = b.write(root)
	if err != nil {
		return nil, err
	}

	if !filepath.IsLocal(filepath.FromSlash(b.module)) {
		return nil, fmt.Errorf("%q is no directory of the source", b.module)
	}

	const output = "binary"

	for _, args := range b.steps.Commands(filepath.Join(work, output)) {
		//nolint:gosec // the go command of the toolchain, with the steps' arguments
		cmd := exec.CommandContext(ctx, goCommand, args[1:]...)
		cmd.Dir = filepath.Join(source, filepath.FromSlash(b.module))
		cmd.Env = environment(work)

		out, failed := cmd.CombinedOutput()
		if failed != nil {
			return nil, fmt.Errorf("%s: %w:\n%s", strings.Join(args, " "), failed, end(out))
		}
	}

	f, err := root.Open(output)
	if err != nil {
		return nil, err
	}

	defer func() { err = errors.Join(err, f.Close()) }()

	contents, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", output, err)
	}

	return contents, nil
}

// The modes of the directories a build works in, and of the files it writes.
const (
	private  fs.FileMode = 0o700
	readable fs.FileMode = 0o600
)

// write writes b's files into the source in root, over any the source has.
func (b *build) write(root *os.Root) error {
	for _, name := range slices.Sorted(maps.Keys(b.files)) {
		at := path.Join("source", name)

		err := root.MkdirAll(path.Dir(at), private)
		if err != nil {
			return err
		}

		err = root.WriteFile(at, []byte(b.files[name]), readable)
		if err != nil {
			return err
		}
	}

	return nil
}

// environment returns the whole environment of a build that works in work: what
// the golang module sets, and nothing of the host's, whose settings would change
// the binary. The caches are the build's own, and leave with it.
func environment(work string) []string {
	return []string{
		"CGO_ENABLED=0",
		"GOTOOLCHAIN=local",
		"GOENV=off",
		// A module is fetched from the proxy only: the go command would run the
		// host's git for any other.
		"GOPROXY=https://" + hosts.GoProxy,
		"GOFLAGS=-modcacherw",
		"GOPATH=" + filepath.Join(work, "go"),
		"GOCACHE=" + filepath.Join(work, "cache"),
		"HOME=" + work,
		"TMPDIR=" + work,
	}
}

// printed is how much of the end of what a go command printed an error quotes.
const printed = 2048

// end returns the end of out, what a go command printed.
func end(out []byte) string {
	text := strings.TrimSpace(string(out))
	if len(text) > printed {
		text = "..." + strings.ToValidUTF8(text[len(text)-printed:], "")
	}

	return text
}
