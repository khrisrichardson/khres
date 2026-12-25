// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package container runs a tool in its Dagger module's container: it implements
// command.Runner over the request's tree, mounted in the container.
//
// It rests on command and the engine's tree.
package container

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Runner runs tools in containers.
type Runner struct {
	// Container returns the container of a tool's module, whose entrypoint is the
	// tool. A module's bindings name only the modules it declares, so the caller
	// says which it has, and it fails for any other.
	Container func(ctx context.Context, tool *command.Tool) (*core.Container, error)
	// Places are the variables that say where the containers keep things for tools,
	// such as GOMODCACHE for one that mounts a cache there, as command.Runner says.
	Places map[string]string
}

var _ command.Runner = Runner{}

// mount is where the tree is mounted in the container.
const mount = "/mnt"

// limits is where a file that holds the time limit is mounted.
const limits = "/run/command"

// Run runs what request asks for, as command.Runner says.
func (r Runner) Run(ctx context.Context, request *command.Request) (*command.Result, error) {
	err := request.Valid()
	if err != nil {
		return nil, err
	}

	env, err := request.Environment(r.Places)
	if err != nil {
		return nil, err
	}

	from, err := directoryOf(request.Tree)
	if err != nil {
		return nil, err
	}

	ready, err := r.prepare(ctx, request, env, from)
	if err != nil {
		return nil, err
	}

	result, ran, err := run(ctx, ready, request)
	if err != nil {
		return nil, err
	}

	if result.Edits, err = edits(ctx, from, ran.Directory(mount)); err != nil {
		return nil, err
	}

	// Dagger has no way to keep one command of a container off the network.
	result.NetworkOpen = !request.Network

	return result, nil
}

// directoryOf returns from as a Dagger directory: the one it holds, for a
// directory.Files, or one with the files of any other. A symbolic link of the
// first may lead out of it, into the container, since Dagger does not say where one
// leads.
func directoryOf(from fs.FS) (*core.Directory, error) {
	if files, ok := from.(*directory.Files); ok {
		return files.Directory, nil
	}

	if err := enclosed(from); err != nil {
		return nil, err
	}

	d, err := directory.Of(from)
	if err != nil {
		return nil, fmt.Errorf("read the tree to run over: %w", err)
	}

	return d, nil
}

// enclosed fails when a symbolic link of from leads out of it, since the tool would
// read, or change, a file of its container in its place.
func enclosed(from fs.FS) error {
	err := fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type() != fs.ModeSymlink {
			return err
		}

		target, err := fs.ReadLink(from, name)
		if err != nil {
			return err
		}

		if path.IsAbs(target) || !fs.ValidPath(path.Join(path.Dir(name), target)) {
			return fmt.Errorf("the symbolic link %s leads out of it, to %s", name, target)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("read the tree to run over: %w", err)
	}

	return nil
}

// prepare returns the container request's tool runs in, over from and with env, once it is
// built, so that the tool's time limit counts none of that.
func (r Runner) prepare(
	ctx context.Context, request *command.Request, env map[string]string, from *core.Directory,
) (*core.Container, error) {
	ctr, err := r.Container(ctx, &request.Tool)
	if err != nil {
		return nil, fmt.Errorf("find the tool's container: %w", err)
	}

	there, err := from.Exists(ctx, request.Dir, core.DirectoryExistsOpts{
		ExpectedType: core.ExistsTypeDirectoryType,
	})
	if err != nil {
		return nil, fmt.Errorf("find the directory to run in: %w", err)
	}

	if !there {
		return nil, fmt.Errorf("the tree has no directory %s", request.Dir)
	}

	ctr, err = placed(ctx, ctr)
	if err != nil {
		return nil, err
	}

	ctr, err = withEnvironment(ctx, ctr, env)
	if err != nil {
		return nil, err
	}

	// Dagger returns what a run it kept did, whatever limit the run had, unless the
	// two differ in what they are given.
	limited := core.NewDirectory().WithNewFile("limit", request.Limit.String())

	ctr, err = ctr.WithMountedDirectory(mount, from).
		WithMountedDirectory(limits, limited).
		WithWorkdir(path.Join(mount, request.Dir)).Sync(ctx)
	if err != nil {
		return nil, fmt.Errorf("make the container to run in: %w", err)
	}

	return ctr, nil
}

// placed returns ctr with its entrypoint named by its path. A container may name it
// alone, to be found on its own PATH, which the tool does not get.
func placed(ctx context.Context, ctr *core.Container) (*core.Container, error) {
	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the container's entrypoint: %w", err)
	}

	if len(entrypoint) == 0 {
		return nil, errors.New("the tool's container has no entrypoint")
	}

	if strings.Contains(entrypoint[0], "/") {
		return ctr, nil
	}

	search, err := ctr.EnvVariable(ctx, "PATH")
	if err != nil {
		return nil, fmt.Errorf("read the container's PATH: %w", err)
	}

	for dir := range strings.SplitSeq(search, ":") {
		name := path.Join(dir, entrypoint[0])
		if !path.IsAbs(name) {
			continue
		}

		there, err := ctr.Exists(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("find %s: %w", name, err)
		}

		if there {
			return ctr.WithEntrypoint(append([]string{name}, entrypoint[1:]...)), nil
		}
	}

	return nil, fmt.Errorf("the tool's container has no %s on its PATH, %q", entrypoint[0], search)
}

// withEnvironment returns ctr with the variables of env and no other.
func withEnvironment(
	ctx context.Context, ctr *core.Container, env map[string]string,
) (*core.Container, error) {
	variables, err := ctr.EnvVariables(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the container's environment: %w", err)
	}

	for i := range variables {
		name, err := variables[i].Name(ctx)
		if err != nil {
			return nil, fmt.Errorf("read the container's environment: %w", err)
		}

		ctr = ctr.WithoutEnvVariable(name)
	}

	for _, name := range slices.Sorted(maps.Keys(env)) {
		ctr = ctr.WithEnvVariable(name, env[name])
	}

	return ctr, nil
}

// run runs request's tool in ctr, and returns its result and the container it
// leaves.
func run(
	ctx context.Context, ctr *core.Container, request *command.Request,
) (*command.Result, *core.Container, error) {
	limited, cancel := context.WithTimeout(ctx, request.Limit)
	defer cancel()

	ran, err := ctr.WithExec(request.Args, core.ContainerWithExecOpts{
		UseEntrypoint: true, Stdin: request.Stdin, Expect: core.ReturnTypeAny,
		DisableDaggerInDagger: true,
	}).Sync(limited)

	switch {
	case ctx.Err() != nil:
		return nil, nil, command.Failed(fmt.Errorf("it was stopped: %w", ctx.Err()), "")
	case limited.Err() != nil:
		return nil, nil, command.Failed(
			fmt.Errorf("it ran past its limit of %s: %w", request.Limit, limited.Err()), "")
	case err != nil:
		return nil, nil, command.Failed(err, "")
	}

	status, err := ran.ExitCode(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read the tool's status: %w", err)
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read what the tool printed: %w", err)
	}

	stderr, err := ran.Stderr(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read what the tool printed: %w", err)
	}

	result, err := request.Ended(status, stdout, stderr)

	return result, ran, err
}

// edits returns what makes to from from. It fails when edits can't say it: a
// symbolic link made or changed, or a file that may now be run or no longer may.
func edits(ctx context.Context, from, to *core.Directory) (tree.Edits, error) {
	changed, err := changedFiles(ctx, to.Changes(from))
	if err != nil || len(changed) == 0 {
		return nil, err
	}

	var out tree.Edits

	for _, name := range changed {
		edit, readErr := editOf(ctx, to, name)
		if readErr != nil {
			return nil, fmt.Errorf("read what the tool changed: %w", readErr)
		}

		out = append(out, edit)
	}

	made, err := directory.Edit(ctx, from, out)
	if err != nil {
		return nil, fmt.Errorf("what the tool changed is no edit of files: %w", err)
	}

	left, err := changedFiles(ctx, to.Changes(made.After()))
	if err != nil {
		return nil, err
	}

	if len(left) > 0 {
		return nil, fmt.Errorf("the tool changed more than the contents of files: "+
			"a symbolic link, or whether a file may be run: %s", strings.Join(left, ", "))
	}

	return out, nil
}

// editOf returns the edit that leaves the file at name as it is in to, or removes
// it when to has no file there.
func editOf(ctx context.Context, to *core.Directory, name string) (tree.Edit, error) {
	there, err := to.Exists(ctx, name, core.DirectoryExistsOpts{
		ExpectedType: core.ExistsTypeRegularType, DoNotFollowSymlinks: true,
	})
	if err != nil {
		return tree.Edit{}, err
	}

	if !there {
		return tree.Remove(name), nil
	}

	contents, err := to.File(name).Contents(ctx)
	if err != nil {
		return tree.Edit{}, err
	}

	return tree.Write(name, contents), nil
}

// changedFiles returns the files, and not the directories, that change changes.
func changedFiles(ctx context.Context, change *core.Changeset) ([]string, error) {
	names, err := directory.Changes{Changeset: change}.Changed(ctx, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("list what the tool changed: %w", err)
	}

	return slices.DeleteFunc(names, func(name string) bool {
		return strings.HasSuffix(name, "/")
	}), nil
}
