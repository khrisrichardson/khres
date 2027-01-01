// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tasks reads which tasks a repository keeps with Backlog.md, which
// holds each as a Markdown file named by its ID, such as
// "backlog/tasks/proj-12 - Fix the door.md". It finds the project's
// configuration and directory where the backlog command does, reads the task
// prefix from that configuration, and runs nothing.
package tasks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// defaultPrefix is the task prefix of a project that sets none.
const defaultPrefix = "task"

// rootConfig is the configuration a project may keep at its root, which alone
// may name another directory than those in directories.
const rootConfig = "backlog.config.yml"

var (
	// directories are where a project keeps its files unless its rootConfig
	// names another, the first with a configuration of its own first.
	directories = []string{"backlog", ".backlog"}
	// configs are the names of the configuration in such a directory.
	configs = []string{"config.yml", "config.yaml"}
	// kept are the directories, in a project's, of the tasks a commit may cite:
	// those open, and those done, which backlog moves. An archived task was
	// given up.
	kept = []string{"tasks", "completed"}
)

// letters is what a task prefix is made of, as backlog init requires.
var letters = regexp.MustCompile(`^[A-Za-z]+$`)

// Tasks are the tasks a repository keeps.
type Tasks struct {
	// Prefix is what each task's ID starts with, before a hyphen and its number,
	// in capitals, as backlog writes an ID: PROJ.
	Prefix string
	// IDs are the IDs of the open and completed tasks, sorted, such as PROJ-12
	// and PROJ-12.1, a subtask of it.
	IDs []string
}

// config is what a project's configuration says that this package reads. backlog
// takes the first two in either case.
type config struct {
	Directory      string `yaml:"backlog_directory"`
	DirectoryCamel string `yaml:"backlogDirectory"`
	Name           string `yaml:"project_name"`
	NameCamel      string `yaml:"projectName"`
	TaskPrefix     string `yaml:"task_prefix"`
}

// Read returns the tasks source keeps, and false when it is no Backlog.md
// project: it has no configuration where backlog looks for one.
func Read(ctx context.Context, source tree.Tree) (Tasks, bool, error) {
	c, ok, err := find(ctx, source)
	if err != nil || !ok {
		return Tasks{}, false, err
	}

	prefix := cmp.Or(c.TaskPrefix, defaultPrefix)
	if !letters.MatchString(prefix) {
		return Tasks{}, false, fmt.Errorf("the Backlog.md task prefix %q is not made of letters alone",
			prefix)
	}

	tasks := Tasks{Prefix: strings.ToUpper(prefix)}
	// The ID a file's name starts with, as backlog reads it.
	named := regexp.MustCompile(`(?i)^` + prefix + `-\d+(?:\.\d+)*`)

	for _, k := range kept {
		files, err := source.Glob(ctx, path.Join(tree.Exactly(path.Join(c.Directory, k)), "*.md"))
		if err != nil {
			return Tasks{}, false, fmt.Errorf("list the tasks in %s: %w", path.Join(c.Directory, k), err)
		}

		for _, file := range files {
			if id := named.FindString(path.Base(file)); id != "" {
				tasks.IDs = append(tasks.IDs, strings.ToUpper(id))
			}
		}
	}

	slices.Sort(tasks.IDs)
	tasks.IDs = slices.Compact(tasks.IDs)

	return tasks, true, nil
}

// find returns the configuration of source's project, its Directory set to where
// the project keeps its files, and false when source has none. As backlog does,
// it takes the configuration at the root first, when that names the project,
// then the one inDirectory finds. Only the root's may name another directory.
func find(ctx context.Context, source tree.Tree) (config, bool, error) {
	root, ok, err := load(ctx, source, rootConfig)
	if err != nil {
		return config{}, false, err
	}

	if !ok || root.Name == "" {
		return inDirectory(ctx, source)
	}

	if root.Directory == "" {
		root.Directory, err = directory(ctx, source)

		return root, err == nil, err
	}

	dir := path.Clean(root.Directory)
	if !isLocal(dir) {
		return config{}, false, fmt.Errorf("%s: the directory %q is outside the project",
			rootConfig, root.Directory)
	}

	root.Directory = dir

	return root, true, nil
}

// inDirectory returns the configuration in the first of directories that has
// one, its Directory set to that directory, and false when none has.
func inDirectory(ctx context.Context, source tree.Tree) (config, bool, error) {
	for _, dir := range directories {
		for _, name := range configs {
			c, ok, err := load(ctx, source, path.Join(dir, name))
			if err != nil {
				return config{}, false, err
			}

			if ok {
				c.Directory = dir

				return c, true, nil
			}
		}
	}

	return config{}, false, nil
}

// directory returns where a project keeps its files whose rootConfig doesn't
// say: the first of directories with a configuration, or else the first source
// has.
func directory(ctx context.Context, source tree.Tree) (string, error) {
	c, ok, err := inDirectory(ctx, source)
	if err != nil {
		return "", err
	}

	if ok {
		return c.Directory, nil
	}

	for _, dir := range directories {
		ok, err := source.Exists(ctx, dir)
		if err != nil {
			return "", fmt.Errorf("look for %s: %w", dir, err)
		}

		if ok {
			return dir, nil
		}
	}

	return "", errors.New(rootConfig + " configures a project with no directory")
}

// isLocal reports whether dir, a clean path, is below the project's root.
func isLocal(dir string) bool {
	return dir != "." && dir != ".." && !path.IsAbs(dir) && !strings.HasPrefix(dir, "../")
}

// load returns the configuration at file, and false when source has none there.
func load(ctx context.Context, source tree.Tree, file string) (config, bool, error) {
	ok, err := source.Exists(ctx, file)
	if err != nil {
		return config{}, false, fmt.Errorf("look for %s: %w", file, err)
	}

	if !ok {
		return config{}, false, nil
	}

	contents, err := source.Contents(ctx, file)
	if err != nil {
		return config{}, false, fmt.Errorf("read %s: %w", file, err)
	}

	var c config
	if err := yaml.Unmarshal([]byte(contents), &c); err != nil {
		return config{}, false, fmt.Errorf("read %s: %w", file, err)
	}

	c.Directory = cmp.Or(c.Directory, c.DirectoryCamel)
	c.Name = cmp.Or(c.Name, c.NameCamel)

	return c, true, nil
}
