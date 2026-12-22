// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/transform/internal/dagger"
)

// workflows are the patterns of the GitHub Actions workflows.
const workflows = ".github/workflows/*.yaml"

// pullRequestPaths are the keys of the paths a workflow's pull_request
// trigger filters on.
var pullRequestPaths = []string{"on", "pull_request", "paths"}

// triggersFiles is what Triggers reads, the workflows and the manifests that
// say what each module is built from and which modules it calls, and writes:
// the paths each workflow's pull_request trigger filters on.
var triggersFiles = declaration.Files{
	Inputs: slices.Concat([]string{workflows}, declaration.ModuleConfig),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{workflows},
		Part: declaration.Field(pullRequestPaths...),
	}},
}

// Triggers writes the pull_request paths of each workflow that filters on them.
//
// Such a workflow runs a module with dagger call, so what it tests is the
// module, the modules it calls as clients, theirs in turn, and the directory
// each --source names. Its paths are the workflow itself, dagger.toml, each of
// those modules' directories and what its dagger-module.toml includes from
// elsewhere, and each --source directory: a change to the code a module is
// built from, even a shared package, runs the workflow, and no list of those
// is kept by hand.
//
// Its stale check fails when a workflow's paths are not those.
// +generate
func (*Transform) Triggers(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, triggersFiles, &cs, &err)

	source := triggersFiles.Source(ws)

	config, err := source.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	modules, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	clients, err := daggertoml.Clients(config)
	if err != nil {
		return nil, err
	}

	includes := map[string][]string{}

	for _, dir := range modules {
		file := path.Join(dir, "dagger-module.toml")

		contents, readErr := source.File(file).Contents(ctx)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", file, readErr)
		}

		if includes[dir], err = declarations.Included(dir, contents); err != nil {
			return nil, err
		}
	}

	files, err := source.Glob(ctx, workflows)
	if err != nil {
		return nil, err
	}

	out := source
	for _, file := range files {
		contents, readErr := source.File(file).Contents(ctx)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", file, readErr)
		}

		got, triggersErr := withTriggers(file, contents, closure{modules, clients, includes})
		if triggersErr != nil {
			return nil, fmt.Errorf("%s: %w", file, triggersErr)
		}

		if got != contents {
			out = out.WithNewFile(file, got)
		}
	}

	return out.Changes(source).Sync(ctx)
}

// closure is what the paths of a module's code are found from: the
// workspace's modules by name, each module's clients and the patterns its
// manifest includes, both by its directory.
type closure struct {
	modules  map[string]string
	clients  map[string][]string
	includes map[string][]string
}

// paths returns the patterns of the code of the modules named names and of
// every client they reach: each one's directory, whole, and what it includes
// from elsewhere, as packageFiles gives it, leaving out a pattern under a
// directory already whole.
func (c closure) paths(names []string) ([]string, error) {
	var next []string

	for _, n := range names {
		dir, ok := c.modules[n]
		if !ok {
			return nil, fmt.Errorf("dagger call names %s, which %s records no module of",
				n, declaration.Config)
		}

		next = append(next, dir)
	}

	reached := map[string]bool{}

	for len(next) > 0 {
		d := next[0]
		next = next[1:]

		if reached[d] {
			continue
		}

		reached[d] = true
		next = append(next, c.clients[d]...)
	}

	dirs := slices.Sorted(maps.Keys(reached))

	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, d+"/**")
	}

	for _, d := range dirs {
		for _, p := range c.includes[d] {
			under := func(whole string) bool { return strings.HasPrefix(p, whole+"/") }
			if !slices.ContainsFunc(dirs, under) {
				out = append(out, packageFiles(p))
			}
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// packageFiles returns p, a pattern a manifest includes, as the files of its
// directory when it names some of them by extension, such as a package's
// *.go and *.s: one path for the package rather than one for each kind of
// file the build reads, and no less than those.
func packageFiles(p string) string {
	dir, base := path.Split(p)
	if strings.HasPrefix(base, "*.") && !strings.ContainsAny(dir, "*?[") {
		return dir + "*"
	}

	return p
}

// daggerCall matches a dagger call of a module, capturing its name, and
// sourceArg an argument a call passes as --source, capturing its value.
var (
	daggerCall = regexp.MustCompile(`\bdagger\s+call\s+([a-z][a-z0-9-]*)`)
	sourceArg  = regexp.MustCompile(`--source[= ](\S+)`)
)

// calls returns the modules the run steps of a workflow, its scripts, call,
// and the directories they pass as --source, each once, in order.
func calls(scripts []string) (modules, sources []string, err error) {
	for _, s := range scripts {
		for _, m := range daggerCall.FindAllStringSubmatch(s, -1) {
			modules = append(modules, m[1])
		}

		for _, m := range sourceArg.FindAllStringSubmatch(s, -1) {
			v := strings.Trim(m[1], `"'`)
			if strings.ContainsAny(v, "$`") {
				return nil, nil, fmt.Errorf("--source %s is not known until the workflow runs", m[1])
			}

			sources = append(sources, path.Clean(v))
		}
	}

	slices.Sort(modules)
	slices.Sort(sources)

	return slices.Compact(modules), slices.Compact(sources), nil
}

// withTriggers returns contents, the workflow at file, with the paths its
// pull_request trigger filters on written as c gives those of what it calls,
// or contents unchanged when the trigger filters on no paths.
func withTriggers(file, contents string, c closure) (string, error) {
	rn, err := kyaml.Parse(contents)
	if err != nil {
		return "", err
	}

	seq, err := rn.Pipe(kyaml.Lookup(pullRequestPaths...))
	if err != nil {
		return "", err
	}

	if seq == nil {
		return contents, nil
	}

	if seq.YNode().Kind != kyaml.SequenceNode || len(seq.YNode().Content) == 0 {
		return "", errors.New("on.pull_request.paths is not a list of paths")
	}

	scripts, err := runScripts(rn)
	if err != nil {
		return "", err
	}

	modules, sources, err := calls(scripts)
	if err != nil {
		return "", err
	}

	if len(modules) == 0 {
		return "", errors.New("on.pull_request.paths filters a workflow that runs no dagger call, " +
			"so nothing says which paths it tests")
	}

	code, err := c.paths(modules)
	if err != nil {
		return "", err
	}

	paths := []string{file, declaration.Config}
	for _, s := range sources {
		paths = append(paths, path.Join(s, "**"))
	}

	paths = append(paths, code...)

	return withSequence(contents, seq.YNode(), paths)
}

// runScripts returns the run script of every step of every job in rn, a
// workflow.
func runScripts(rn *kyaml.RNode) ([]string, error) {
	jobs, err := rn.Pipe(kyaml.Lookup("jobs"))
	if err != nil || jobs == nil {
		return nil, err
	}

	var out []string

	err = jobs.VisitFields(func(job *kyaml.MapNode) error {
		steps, lookupErr := job.Value.Pipe(kyaml.Lookup("steps"))
		if lookupErr != nil || steps == nil {
			return lookupErr
		}

		return steps.VisitElements(func(step *kyaml.RNode) error {
			run, runErr := step.Pipe(kyaml.Lookup("run"))
			if runErr != nil || run == nil {
				return runErr
			}

			out = append(out, run.YNode().Value)

			return nil
		})
	})

	return out, err
}

// withSequence returns contents with the lines of seq, a block sequence of
// one-line items at its key's indentation, replaced by one item for each of
// items, in order.
func withSequence(contents string, seq *kyaml.Node, items []string) (string, error) {
	lines := strings.SplitAfter(contents, "\n")

	first, last := seq.Content[0], seq.Content[len(seq.Content)-1]
	for i, item := range seq.Content {
		if item.Kind != kyaml.ScalarNode || item.Line != first.Line+i {
			return "", fmt.Errorf("line %d: the paths are not one scalar to a line", item.Line)
		}
	}

	indent := strings.Repeat(" ", first.Column-3)

	var b strings.Builder

	for _, item := range items {
		s, err := kyaml.NewScalarRNode(item).String()
		if err != nil {
			return "", err
		}

		b.WriteString(indent + "- " + s)
	}

	before := strings.Join(lines[:first.Line-1], "")

	return before + b.String() + strings.Join(lines[last.Line:], ""), nil
}
