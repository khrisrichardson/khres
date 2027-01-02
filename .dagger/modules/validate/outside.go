// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"
	"golang.org/x/tools/txtar"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/validate/outside"
)

// outsideAtOnce is how many modules Outside runs at a time, each in an engine's memory with
// the tools of its controls.
const outsideAtOnce = 4

// errNoModules is why nothing could be run elsewhere.
var errNoModules = errors.New("its dagger.toml names no module meant for others")

// Outside fails when a module of repository doesn't work in a workspace that holds nothing
// of that repository. It returns, in Markdown, the modules it ran and how each of their checks
// and generators ended.
//
// Everything else here runs a module in the repository it comes from, where a module that
// quietly depends on it passes. So this installs each module meant for others, one that
// commit's dagger.toml names below modules, by its address at commit, in a workspace that
// holds one text file. It runs all the module's checks and generators there, and its
// generators once more in one whose files are out of date, each of them a second time on what
// it wrote there, and its checks once more in one where all is in order. It finds:
//
//   - a module that doesn't load;
//   - a check that plants what it judges and fails, as the module's controls do, each of
//     which gives a check an input that it must report, one that it must pass or one that it
//     can't judge;
//   - a module with other checks and none like that;
//   - a check or generator whose error names a file of the module's own repository;
//   - a generator that would write a file of that repository, which isn't there;
//   - a generator that fails on the outdated files, or changes none of them, unless all
//     that it declares it writes is in its own module;
//   - a generator that changes what it wrote itself, or fails on it;
//   - a check that fails where all is in order, unless it is known to judge nothing there.
//
// Another check that fails in the workspace is as it must be, since that gives it nothing to
// judge.
//
// It is not a check, since commit has to be public before a module can be installed at it.
// +cache="session"
func (*Validate) Outside(
	ctx context.Context,
	// The GitHub repository the modules are in, as owner/name.
	repository string,
	// The commit to install them at, in full.
	commit string,
	// The names of the modules to run. All of them without any.
	// +optional
	only []string,
	// A value made for this one run, which its receipt repeats.
	// +optional
	nonce string,
) (string, error) {
	tree := core.Git(github + repository).Commit(commit).Tree()

	return (&elsewhereRun{
		config: tree.File(declaration.Config),
		files: tree.Filter(core.DirectoryFilterOpts{
			Include: []string{project.Root + "/**", ".dagger/**"},
		}),
		workspace: core.NewDirectory().WithNewFile("README.txt", "Another repository.\n"),
		outdated:  directoryOf(outside.Outdated()),
		tidy:      directoryOf(outside.Tidy()),
		reference: func(dir string) string {
			return strings.TrimPrefix(github, "https://") + repository + "/" + dir + "@" + commit
		},
		only: only, nonce: nonce,
	}).run(ctx)
}

// elsewhereRun is what Outside runs, and where.
type elsewhereRun struct {
	// config is the dagger.toml that names the modules, and files what their repository
	// holds.
	config *core.File
	files  *core.Directory
	// workspace is where they are installed, by what reference returns for their directory,
	// outdated where their generators have something to change, and tidy where their checks
	// have something to pass.
	workspace *core.Directory
	outdated  *core.Directory
	tidy      *core.Directory
	reference func(dir string) string
	only      []string
	nonce     string
}

// run is Outside of r.
func (r *elsewhereRun) run(ctx context.Context) (string, error) {
	table := ""

	err := keep(ctx, "validate outside", func(run *sarif.Run) error {
		outcome.Repeat(run, r.nonce)

		modules, err := r.modules(ctx)
		if err != nil {
			return err
		}

		held, err := r.files.Glob(ctx, "**")
		if err != nil {
			return fmt.Errorf("list the repository's files: %w", err)
		}

		holds := make(map[string]bool, len(held))
		for _, p := range held {
			holds[path.Clean(p)] = true
		}

		group, inGroup := errgroup.WithContext(ctx)
		group.SetLimit(outsideAtOnce)

		for i := range modules {
			group.Go(func() error {
				r.runModule(inGroup, &modules[i])

				return inGroup.Err()
			})
		}

		if err := group.Wait(); err != nil {
			return fmt.Errorf("run the modules: %w", err)
		}

		if err := r.keepers(ctx, modules); err != nil {
			return err
		}

		for i := range modules {
			outcome.Reported(run, outcome.KindDirectory, modules[i].Dir)
		}

		judge(run, outside.Judge(modules, func(p string) bool { return holds[p] }))

		table = outside.Table(modules)

		return nil
	})

	return table, err
}

// keepers marks each generator of modules that changed none of the outdated files and
// declares that it writes in its own module alone.
func (r *elsewhereRun) keepers(ctx context.Context, modules []outside.Module) error {
	var names []string

	for i := range modules {
		for _, e := range modules[i].Repairs {
			if e.Says == "" && len(e.Writes) == 0 {
				names = append(names, modules[i].Name+"/"+e.Name)
			}
		}
	}

	if len(names) == 0 {
		return nil
	}

	// Checks reads what any function declares, and says nothing of one that declares nothing.
	declared, err := declarations.Checks(ctx, treedirectory.Tree{
		Directory: r.files.WithFile(declaration.Config, r.config),
	}, nil, names, nil)
	if err != nil {
		return fmt.Errorf("read what the generators write: %w", err)
	}

	for i := range modules {
		for j := range modules[i].Repairs {
			e := &modules[i].Repairs[j]

			var writes []string
			for _, o := range declared[modules[i].Name+"/"+e.Name].Outputs {
				writes = append(writes, o.Paths...)
			}

			e.Keeps = outside.Within(writes, modules[i].Dir)
		}
	}

	return nil
}

// modules returns the modules to run, by name: those below project.Root, or of these the
// ones named by only, each of which must be there.
func (r *elsewhereRun) modules(ctx context.Context) ([]outside.Module, error) {
	contents, err := r.config.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	dirs, err := daggertoml.Modules(contents)
	if err != nil {
		return nil, err
	}

	maps.DeleteFunc(dirs, func(_, dir string) bool {
		_, ok := project.Of(dir)

		return !ok
	})

	names := r.only
	if len(names) == 0 {
		names = slices.Sorted(maps.Keys(dirs))
	}

	if len(names) == 0 {
		return nil, errNoModules
	}

	modules := make([]outside.Module, len(names))

	for i, name := range names {
		dir, ok := dirs[name]
		if !ok {
			return nil, fmt.Errorf("%s names no module %s below %s", declaration.Config, name, project.Root)
		}

		modules[i] = outside.Module{Name: name, Dir: dir}
	}

	return modules, nil
}

// runModule fills m with how its checks and generators ended in the workspace.
func (r *elsewhereRun) runModule(ctx context.Context, m *outside.Module) {
	artifacts := r.workspace.AsWorkspace().WithModule(r.reference(m.Dir)).Artifacts()

	if err := fill(ctx, artifacts, m); err != nil {
		m.Unloaded = err.Error()

		return
	}

	in := func(files *core.Directory) *core.Artifacts {
		return files.AsWorkspace().WithModule(r.reference(m.Dir)).Artifacts()
	}

	after := func(changes *core.Changeset) *core.Artifacts {
		return in(r.outdated.WithChanges(changes))
	}

	generators, repairs, err := generatedAll(ctx, in(r.outdated), after)
	if err != nil {
		m.Unloaded = err.Error()

		return
	}

	m.Repairs = repairs

	// What a check plants is the same everywhere, and ran already.
	m.Passes, err = checkedAll(ctx, in(r.tidy), generators, func(e outside.Ended) bool {
		return !e.Planted
	})
	if err != nil {
		m.Unloaded = err.Error()
	}
}

// directoryOf returns a directory of files.
func directoryOf(files []txtar.File) *core.Directory {
	dir := core.NewDirectory()
	for _, f := range files {
		dir = dir.WithNewFile(f.Name, string(f.Data))
	}

	return dir
}

// fill runs the checks and generators of artifacts, and fills m with how each ended. Its
// error is why one could not be found, or asked how it ended.
func fill(ctx context.Context, artifacts *core.Artifacts, m *outside.Module) error {
	generators, ended, err := generatedAll(ctx, artifacts, nil)
	if err != nil {
		return err
	}

	m.Generators = ended

	m.Checks, err = checkedAll(ctx, artifacts, generators, func(outside.Ended) bool { return true })

	return err
}

// checkedAll runs the checks of artifacts that wanted reports, and returns how each ended,
// but for those of whether what one of generators writes is up to date.
func checkedAll(
	ctx context.Context, artifacts *core.Artifacts, generators [][]string,
	wanted func(outside.Ended) bool,
) ([]outside.Ended, error) {
	found, err := pathsOf(ctx, artifacts.FilterDirectives([]string{"check"}))
	if err != nil {
		return nil, err
	}

	all := make([]outside.Ended, 0, len(found))

	for _, p := range found {
		// Whether a generator's files are up to date is a check of its own, which asks what
		// the generator writes.
		if slices.ContainsFunc(generators, func(g []string) bool {
			return slices.Equal(g, p[:len(p)-1])
		}) {
			continue
		}

		ended, err := checkAt(ctx, artifacts, p)
		if err != nil {
			return nil, err
		}

		if !wanted(ended) {
			continue
		}

		if ended.Says, err = checked(ctx, artifacts, p); err != nil {
			return nil, err
		}

		all = append(all, ended)
	}

	return all, nil
}

// pathsOf returns the path of each of artifacts, from its module's name on.
func pathsOf(ctx context.Context, artifacts *core.Artifacts) ([][]string, error) {
	items, err := artifacts.Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list what the module declares: %w", err)
	}

	paths := make([][]string, len(items))
	for i := range items {
		if paths[i], err = items[i].Path(ctx); err != nil {
			return nil, fmt.Errorf("name what the module declares: %w", err)
		}
	}

	return paths, nil
}

// nameBelow returns the name of what is at p below its module.
func nameBelow(p []string) string { return strings.Join(p[1:], "/") }

// checkAt returns the check at p, which has not run, with whether it plants what it judges.
func checkAt(ctx context.Context, artifacts *core.Artifacts, p []string) (outside.Ended, error) {
	check := outside.Ended{Name: nameBelow(p)}

	takes, err := artifacts.FilterPath(p).One().Arguments(ctx)
	if err != nil {
		return check, fmt.Errorf("list what %s takes: %w", check.Name, err)
	}

	// A check of a collection's item, which lies further below, judges the item.
	const ofModule = 2

	check.Planted = len(p) == ofModule && len(takes) == 0

	return check, nil
}

// checked runs the check at p and returns its error, or "" when it passed.
func checked(ctx context.Context, artifacts *core.Artifacts, p []string) (string, error) {
	name := nameBelow(p)

	found, err := artifacts.FilterPath(p).AsChecks(ctx)
	if err != nil {
		return "", fmt.Errorf("find %s: %w", name, err)
	}

	if len(found) != 1 {
		return "", fmt.Errorf("found %d checks named %s", len(found), name)
	}

	failed, err := found[0].Error(ctx)
	if err != nil {
		return "", fmt.Errorf("run %s: %w", name, err)
	}

	if failed == nil {
		return "", nil
	}

	message, err := failed.Message(ctx)
	if err != nil {
		return "", fmt.Errorf("read the error of %s: %w", name, err)
	}

	return message, nil
}

// generatedAll runs the generators of artifacts, and returns the path of each and how it
// ended. One that changed something runs again in what after returns for its changes, the
// same module in a workspace that has them, unless after is nil.
func generatedAll(
	ctx context.Context, artifacts *core.Artifacts, after func(*core.Changeset) *core.Artifacts,
) (paths [][]string, all []outside.Ended, err error) {
	paths, err = pathsOf(ctx, artifacts.FilterDirectives([]string{"generate"}))
	if err != nil {
		return nil, nil, err
	}

	all = make([]outside.Ended, len(paths))

	for i, p := range paths {
		var changes *core.Changeset

		if all[i], changes, err = generated(ctx, artifacts, p); err != nil {
			return nil, nil, err
		}

		if after == nil || len(all[i].Writes) == 0 {
			continue
		}

		again, more, err := generated(ctx, after(changes), p)
		if err != nil {
			return nil, nil, err
		}

		all[i].Again = &again

		if again.Says == "" {
			removed, err := more.RemovedPaths(ctx)
			if err != nil {
				return nil, nil, fmt.Errorf("list the files it removes: %w", err)
			}

			again.Writes = append(again.Writes, removed...)
		}
	}

	return paths, all, nil
}

// generated runs the generator at p and returns how it ended, with the files that it would
// add or change, and its changes.
func generated(
	ctx context.Context, artifacts *core.Artifacts, p []string,
) (ended outside.Ended, changes *core.Changeset, err error) {
	ended.Name = nameBelow(p)

	found, err := artifacts.FilterPath(p).AsGenerators(ctx)
	if err != nil {
		return ended, nil, fmt.Errorf("find %s: %w", ended.Name, err)
	}

	if len(found) != 1 {
		return ended, nil, fmt.Errorf("found %d generators named %s", len(found), ended.Name)
	}

	// What a generator says when it fails is what reading its changes says.
	changes = found[0].Changeset()
	ended.Writes, err = written(ctx, changes)
	ended.Says = says(err)

	return ended, changes, nil
}

// written returns the files that changes add or change.
func written(ctx context.Context, changes *core.Changeset) ([]string, error) {
	added, err := changes.AddedPaths(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the files it adds: %w", err)
	}

	modified, err := changes.ModifiedPaths(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the files it changes: %w", err)
	}

	return slices.Concat(added, modified), nil
}

// says returns the text of err, or "" for none.
func says(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
