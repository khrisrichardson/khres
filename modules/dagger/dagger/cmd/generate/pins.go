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

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/dagger-generate/internal/dagger"
)

// pinsFile is the Go file Pins writes beside each module's env.yaml.
const pinsFile = "pins.gen.go"

// pinsFiles is what Pins reads, each env.yaml and the go.mod beside it, and
// writes: the Go file beside each env.yaml of a Go module.
var pinsFiles = declaration.Files{
	Inputs: []string{"**/" + envFile, declaration.GoMods},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Beside: "**/" + envFile, Paths: []string{pinsFile},
	}},
}

// Pins writes each module's pins as Go, from its env.yaml.
//
// A module reads what its env.yaml pins, such as the version of the tool it
// installs, from the pins.gen.go Pins writes beside it, not by parsing env.yaml
// when it runs: pinned returns what a setter writes, pinnedDigest the tag and
// digest of a release asset or an image, pinnedCommit the tag and commit of a
// Git pin, and wolfiPackages the Wolfi packages, as apk add takes them. So a
// module imports no package to read its own pins. The pin transformers move
// env.yaml, and Pins writes the file again in the same reconcile; its stale
// check fails when a pin moved and the file did not.
// +generate
func (*DaggerGenerate) Pins(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, pinsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, pinsFiles)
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

		// Only a Go module's code reads the file.
		module, err := src.Exists(ctx, path.Join(dir, goModFile))
		if err != nil {
			return nil, err
		}

		if !module {
			continue
		}

		env, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		code, err := pinsCode(file, []byte(env))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithNewFile(path.Join(dir, pinsFile), code)
	}

	return out.Changes(src), nil
}

// pinnedValue is what a setter writes.
type pinnedValue struct {
	Setter, Value string
}

// pinnedHash is a tag and the digest or commit beside it, by the setter that
// pins them.
type pinnedHash struct {
	Setter, Tag, Hash string
}

// modulePins is what pins.gen.go.tmpl is rendered with.
type modulePins struct {
	File          string        // the env.yaml, from the workspace root
	Values        []pinnedValue // what each setter writes, by setter
	Digests       []pinnedHash  // the tag and digest of each setter that pins one
	Commits       []pinnedHash  // the tag and commit of each Git setter
	WolfiPackages []string      // the Wolfi packages, as apk add takes them
}

// pinsCode returns pins.gen.go for env, the contents of the env.yaml at file:
// what each of its setters writes, read as the pins package reads a pin, and
// the tag and digest or commit of each that pins one, read as PinnedDigest and
// PinnedCommit read them. It fails on a line it cannot read, as they do, and
// on a setter that writes two values.
func pinsCode(file string, env []byte) (string, error) {
	values := map[string]string{}
	digests := map[string]pinnedHash{}
	commits := map[string]pinnedHash{}

	for line := range strings.Lines(string(env)) {
		pins, ok := khrespins.Parse(line)
		if !ok {
			continue
		}

		for i := range pins {
			setter, value := pins[i].Setter, pins[i].Pinned()
			if was, twice := values[setter]; twice && was != value {
				return "", fmt.Errorf("${%s} writes %q and %q", setter, was, value)
			}

			values[setter] = value
		}

		setter := pins[0].Setter
		if tag, digest, err := khrespins.PinnedDigest(env, setter); err == nil {
			digests[setter] = pinnedHash{Setter: setter, Tag: tag, Hash: digest}
		}

		if tag, commit, err := khrespins.PinnedCommit(env, setter); err == nil {
			commits[setter] = pinnedHash{Setter: setter, Tag: tag, Hash: commit}
		}
	}

	packages, err := wolfios.Packages(env)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return "", err
	}

	p := modulePins{File: file, WolfiPackages: packages}
	for _, setter := range slices.Sorted(maps.Keys(values)) {
		p.Values = append(p.Values, pinnedValue{Setter: setter, Value: values[setter]})
	}

	p.Digests = slices.SortedFunc(maps.Values(digests), bySetter)
	p.Commits = slices.SortedFunc(maps.Values(commits), bySetter)

	return render("pins.gen.go.tmpl", p)
}

// bySetter orders pins by their setters.
func bySetter(a, b pinnedHash) int {
	return strings.Compare(a.Setter, b.Setter)
}
