// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

// Package host runs a tool as a process on the host, with no container: it
// implements command.Runner over a copy of the request's tree, in a directory
// of its own that it removes after.
//
// It is no sandbox. The tool runs as the user who runs it, so it can read and
// write what they can outside the tree, and reach the network, which the
// result says when the request forbids it. A process the tool starts is killed
// when the tool ends or its time is up, unless it left the tool's process group.
//
// Installer gives a Runner the binaries it runs.
//
// It rests on command and the engine's tree.
package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Runner runs tools on the host.
type Runner struct {
	// Binary returns the absolute path of a tool's binary, as Installer.Binary
	// does. It fails for one it can't give, such as one whose install form the
	// host can't honor, so no other binary of the same name runs in its place.
	Binary func(ctx context.Context, tool *command.Tool) (string, error)
	// Places are the variables that say where the host keeps things for tools, such
	// as GOMODCACHE, as command.Runner says.
	Places map[string]string
}

var _ command.Runner = Runner{}

// Run runs what request asks for, as command.Runner says.
func (r Runner) Run(
	ctx context.Context, request *command.Request,
) (result *command.Result, err error) {
	err = request.Valid()
	if err != nil {
		return nil, err
	}

	env, err := request.Environment(r.Places)
	if err != nil {
		return nil, err
	}

	binary, err := r.Binary(ctx, &request.Tool)
	if err != nil {
		return nil, fmt.Errorf("find the tool's binary: %w", err)
	}

	if !filepath.IsAbs(binary) {
		return nil, fmt.Errorf("the tool's binary is %q, want an absolute path", binary)
	}

	scratch, err := os.MkdirTemp("", "command-")
	if err != nil {
		return nil, fmt.Errorf("make a directory to run in: %w", err)
	}

	defer func() {
		if removeErr := os.RemoveAll(scratch); removeErr != nil {
			result, err = nil, errors.Join(err, fmt.Errorf("remove what the tool ran in: %w", removeErr))
		}
	}()

	files := filepath.Join(scratch, "tree")

	err = lay(files, request.Tree)
	if err != nil {
		return nil, err
	}

	result, err = run(ctx, binary, scratch, files, env, request)
	if err != nil {
		return nil, err
	}

	if result.Edits, err = edits(ctx, request.Tree, files); err != nil {
		return nil, err
	}

	result.NetworkOpen = !request.Network

	return result, nil
}

// lay writes from to dir, which is not there yet. It fails when a symbolic
// link leads out of the tree, since the tool would change what it leads to.
func lay(dir string, from fs.FS) (err error) {
	err = os.CopyFS(dir, from)
	if err != nil {
		return fmt.Errorf("write the tree to run over: %w", err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the tree to run over: %w", err)
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type() != fs.ModeSymlink {
			return err
		}

		if _, err := root.Stat(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the tree's symbolic link %s leads to no file in it: %w", name, err)
		}

		return nil
	})
}

// run runs binary as request asks, over files and with env, and keeps what it prints in
// scratch: a file, unlike a pipe, is not held open by what the tool leaves
// running.
func run(
	ctx context.Context, binary, scratch, files string, env map[string]string,
	request *command.Request,
) (result *command.Result, err error) {
	streams, err := os.OpenRoot(scratch)
	if err != nil {
		return nil, fmt.Errorf("open the directory to run in: %w", err)
	}

	defer func() { err = errors.Join(err, streams.Close()) }()

	const stdin, stdout, stderr = "stdin", "stdout", "stderr"

	err = streams.WriteFile(stdin, []byte(request.Stdin), private)
	if err != nil {
		return nil, fmt.Errorf("write the tool's input: %w", err)
	}

	limited, cancel := context.WithTimeout(ctx, request.Limit)
	defer cancel()

	//nolint:gosec // G204: the binary and arguments the request names, with no shell.
	cmd := exec.CommandContext(limited, binary, request.Args...)
	cmd.Dir = filepath.Join(files, filepath.FromSlash(request.Dir))
	cmd.Env = environment(env)
	// A process group of its own, so that killing it reaches what it started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return kill(cmd.Process.Pid) }

	in, err := streams.Open(stdin)
	if err != nil {
		return nil, fmt.Errorf("open the tool's input: %w", err)
	}

	defer func() { err = errors.Join(err, in.Close()) }()

	out, err := streams.Create(stdout)
	if err != nil {
		return nil, fmt.Errorf("open the tool's output: %w", err)
	}

	defer func() { err = errors.Join(err, out.Close()) }()

	errs, err := streams.Create(stderr)
	if err != nil {
		return nil, fmt.Errorf("open the tool's output: %w", err)
	}

	defer func() { err = errors.Join(err, errs.Close()) }()

	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errs

	err = cmd.Start()
	if err != nil {
		return nil, command.Failed(fmt.Errorf("start it: %w", err), "")
	}

	waited := cmd.Wait()
	left := end(cmd.Process.Pid)

	printed, err := streams.ReadFile(stdout)
	if err != nil {
		return nil, fmt.Errorf("read what the tool printed: %w", err)
	}

	complained, err := streams.ReadFile(stderr)
	if err != nil {
		return nil, fmt.Errorf("read what the tool printed: %w", err)
	}

	err = errors.Join(stopped(ctx, limited, request.Limit, cmd, waited), left)
	if err != nil {
		return nil, command.Failed(err, string(complained))
	}

	return request.Ended(cmd.ProcessState.ExitCode(), string(printed), string(complained))
}

// private is the mode of a file only the user who runs the tool may read.
const private fs.FileMode = 0o600

// environment returns env as a process takes it. It is never nil, which would
// give the process the caller's.
func environment(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for name, value := range env {
		out = append(out, name+"="+value)
	}

	slices.Sort(out)

	return out
}

// stopped returns why cmd, which Wait returned waited for, did not end by
// itself, or nil when it did. One whose time was up did not, whatever status it
// exited with, since what it started may have been killed under it.
func stopped(
	ctx, limited context.Context, limit time.Duration, cmd *exec.Cmd, waited error,
) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("it was stopped: %w", err)
	}

	if err := limited.Err(); err != nil {
		return fmt.Errorf("it ran past its limit of %s: %w", limit, err)
	}

	// Wait returns an error for each status but 0, which the caller judges.
	if waited != nil && !cmd.ProcessState.Exited() {
		return fmt.Errorf("it was killed: %w", waited)
	}

	return nil
}

// kill kills each process of the group of the process pid.
func kill(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}

	if err != nil {
		return fmt.Errorf("kill the process group %d: %w", pid, err)
	}

	return nil
}

// How long end waits for the processes it killed to be gone, and between looks.
const (
	patience = 5 * time.Second
	pause    = 5 * time.Millisecond
)

// end kills what the process pid, which has ended, left running, and returns
// once it is gone, so that nothing writes to the tree while it is read.
func end(pid int) error {
	for deadline := time.Now().Add(patience); time.Now().Before(deadline); time.Sleep(pause) {
		err := kill(pid)
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("kill what it left running: %w", err)
		}
	}

	return errors.New("what it left running could not be killed")
}

// edits returns what makes from the tree in dir. It fails when edits can't say
// it: a symbolic link made or changed, or a file that may now be run or no
// longer may. A directory added or removed with no file in it is no change.
func edits(ctx context.Context, from fs.FS, dir string) (tree.Edits, error) {
	to := os.DirFS(dir)
	if err := readable(to); err != nil {
		return nil, err
	}

	changed, err := changedFiles(ctx, tree.Diff{From: from, To: to})
	if err != nil {
		return nil, err
	}

	var out tree.Edits

	for _, name := range changed {
		info, statErr := fs.Lstat(to, name)

		switch {
		case errors.Is(statErr, fs.ErrNotExist) || statErr == nil && info.IsDir():
			out = append(out, tree.Remove(name))
		case statErr != nil:
			return nil, fmt.Errorf("read what the tool changed: %w", statErr)
		case info.Mode().IsRegular():
			contents, readErr := fs.ReadFile(to, name)
			if readErr != nil {
				return nil, fmt.Errorf("read what the tool changed: %w", readErr)
			}

			out = append(out, tree.Write(name, string(contents)))
		}
	}

	made, err := out.Diff(from)
	if err != nil {
		return nil, fmt.Errorf("what the tool changed is no edit of files: %w", err)
	}

	left, err := changedFiles(ctx, tree.Diff{From: made.To, To: to})
	if err != nil {
		return nil, err
	}

	if len(left) > 0 {
		return nil, fmt.Errorf("the tool changed more than the contents of files: "+
			"a symbolic link, or whether a file may be run: %s", strings.Join(left, ", "))
	}

	return out, nil
}

// readable fails when a file of fsys is none a tree holds, such as a named
// pipe, which reading would wait on.
func readable(fsys fs.FS) error {
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if kind := entry.Type(); kind != 0 && kind != fs.ModeDir && kind != fs.ModeSymlink {
			return fmt.Errorf("%s is no file, directory or symbolic link", name)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("read the tree the tool left: %w", err)
	}

	return nil
}

// changedFiles returns the files, and not the directories, that change changes.
func changedFiles(ctx context.Context, change tree.Diff) ([]string, error) {
	names, err := change.Changed(ctx, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("list what the tool changed: %w", err)
	}

	return slices.DeleteFunc(names, func(name string) bool {
		return strings.HasSuffix(name, "/")
	}), nil
}
