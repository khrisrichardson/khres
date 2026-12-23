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

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	modulesources "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/sources"

	"dagger/generate/internal/dagger"
)

// transformerKind is the kind of every pin transformer's explicit
// Transformer, whatever its API, each named by the setter it pins.
const transformerKind = "Transformer"

// sourcesHeader heads each module's sources.yaml.
const sourcesHeader = "# The sources this module runs with, as generate/sources\n" +
	"# writes them from env.yaml: a tool.yaml's own CLI is not among them.\n"

// sourcesFiles is what Sources reads, each env.yaml, the record beside it and
// the YAML files an explicit Transformer may be in, and writes: the
// sources.yaml beside each env.yaml.
var sourcesFiles = declaration.Files{
	Inputs: append([]string{"**/" + envFile, "**/" + record.File}, khrespins.Patterns...),
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Beside: "**/" + envFile, Paths: []string{modulesources.File},
	}},
}

// Sources writes each module's sources.yaml from its env.yaml.
//
// env.yaml pins each value by a setter that names its source; sources.yaml
// names the same sources by their purl, without a version, and the policy the
// module follows for a source where it is not the default, which a qualifier
// on the setter names. A tool module's own CLI is named by how its tool.yaml
// installs it, so it is left out, and env.yaml must pin it. It fails for a
// setter that names no source, for a source pinned by two policies, and for a
// policy no explicit Transformer defines. Its stale check fails when
// sources.yaml and env.yaml disagree. env.yaml is the source of truth until
// sources.yaml and its lock replace it.
// +generate
func (*Generate) Sources(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, sourcesFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, sourcesFiles)
	if err != nil {
		return nil, err
	}

	defined, err := definedTransformers(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	envs, err := src.Glob(ctx, "**/"+envFile)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", envFile, err)
	}

	out := src

	for _, file := range envs {
		dir := path.Dir(file)

		env, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		cli, err := cliSource(ctx, src, dir)
		if err != nil {
			return nil, err
		}

		s, err := sourcesOf(env, cli, defined)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		contents, err := modulesources.Marshal(sourcesHeader, s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithNewFile(path.Join(dir, modulesources.File), contents)
	}

	return out.Changes(src), nil
}

// cliSource returns the purl of the CLI the tool.yaml in dir installs, or ""
// when dir has none.
func cliSource(ctx context.Context, src *dagger.Directory, dir string) (string, error) {
	file := path.Join(dir, record.File)

	found, err := src.Exists(ctx, file)
	if err != nil || !found {
		return "", err
	}

	r, err := readRecord(ctx, src, file)
	if err != nil {
		return "", err
	}

	purl, err := r.Source()
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}

	return purl, nil
}

// sourcesOf returns the sources env pins, without cli, the purl of a tool
// module's own CLI, which env must pin; defined holds the setter of each
// explicit Transformer, which a policy must be.
func sourcesOf(env, cli string, defined map[string]bool) (*modulesources.Sources, error) {
	policies := map[string]string{}

	var problems []error

	for line := range strings.Lines(env) {
		pins, ok := khrespins.Parse(line)
		if !ok {
			continue
		}

		for i := range pins {
			source, err := khrespins.SourceOf(pins[i].Setter)
			if err != nil {
				problems = append(problems, err)

				continue
			}

			if was, seen := policies[source.Purl]; seen && was != source.Policy {
				problems = append(problems,
					fmt.Errorf("pins %s by policies %q and %q", source.Purl, was, source.Policy))
			}

			policies[source.Purl] = source.Policy

			// A tag's commit follows the policy of its tag, whose setter names
			// the Transformer.
			name := strings.TrimSuffix(pins[i].Setter, commitSuffix)
			if source.Policy != "" && !defined[name] {
				problems = append(problems, fmt.Errorf("${%s} follows policy %q, "+
					"which no Transformer named %s defines", pins[i].Setter, source.Policy, name))
			}
		}
	}

	if cli != "" {
		if policy, pinned := policies[cli]; !pinned {
			problems = append(problems, fmt.Errorf("pins nowhere %s, which %s installs", cli,
				record.File))
		} else if policy != "" {
			problems = append(problems, fmt.Errorf("pins %s, which %s installs, by policy %q",
				cli, record.File, policy))
		}

		delete(policies, cli)
	}

	if err := errors.Join(problems...); err != nil {
		return nil, err
	}

	s := &modulesources.Sources{Requires: slices.Sorted(maps.Keys(policies))}
	maps.DeleteFunc(policies, func(_, policy string) bool { return policy == "" })

	if len(policies) > 0 {
		s.Policies = policies
	}

	return s, nil
}

// definedTransformers returns the name of each explicit Transformer of
// source, the setter it pins: each document of its kind, of any pin
// transformer's API, in any YAML file the pin transformers read.
func definedTransformers(ctx context.Context, source tree.Tree) (map[string]bool, error) {
	found, err := khrespins.Resources(ctx, source, "", transformerKind)
	if err != nil {
		return nil, err
	}

	defined := map[string]bool{}
	for _, r := range found {
		defined[r.Node.GetName()] = true
	}

	return defined, nil
}
