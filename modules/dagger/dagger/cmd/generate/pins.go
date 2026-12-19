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

	"github.com/pelletier/go-toml/v2"

	daggername "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/dagger-generate/internal/dagger"
)

// pinsFile is the Go file Pins writes beside each module's env.yaml.
const pinsFile = "pins.gen.go"

// lockFile is the Go file Pins writes beside the env.yaml of each Dagger module,
// with the lock of the Wolfi packages it installs and its generator.
const lockFile = "lock.gen.go"

// pinsFiles is what Pins reads, each env.yaml and the go.mod and
// dagger-module.toml beside it, and writes: the Go files beside each env.yaml
// of a Go module.
var pinsFiles = declaration.Files{
	Inputs: []string{"**/" + envFile, gomodule.GoMods, "**/" + moduleFile},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Beside: "**/" + envFile, Paths: []string{pinsFile, lockFile},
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
//
// Beside the env.yaml of each Dagger module, it writes lock.gen.go, with
// wolfiLock, the lock for the wolfi module to install wolfiPackages from, and,
// when env.yaml pins Wolfi packages, the module's WolfiLock generator, which
// writes that lock; with none, wolfiLock returns no lock. A module whose
// env.yaml pins wolfi-base provides the image, and locks its own packages.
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

	base, err := baseModule(ctx, src, envs)
	if err != nil {
		return nil, err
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

		if out, err = withLockCode(ctx, src, out, file, []byte(env), base); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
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

// withLockCode returns out with lock.gen.go beside file, the env.yaml env of a
// Go module of src, when the module is a Dagger module that does not provide
// wolfi-base, and without it otherwise.
func withLockCode(
	ctx context.Context, src, out *dagger.Directory, file string, env []byte, base string,
) (*dagger.Directory, error) {
	dir := path.Dir(file)
	target := path.Join(dir, lockFile)

	module, err := src.Exists(ctx, path.Join(dir, moduleFile))
	if err != nil {
		return nil, err
	}

	if !module {
		return out.WithoutFile(target), nil
	}

	manifest, err := src.File(path.Join(dir, moduleFile)).Contents(ctx)
	if err != nil {
		return nil, err
	}

	code, err := lockCode(file, []byte(manifest), env, base)
	if err != nil || code == "" {
		return out.WithoutFile(target), err
	}

	return out.WithNewFile(target, code), nil
}

// moduleLock is what lock.gen.go.tmpl is rendered with.
type moduleLock struct {
	File   string // the env.yaml, from the workspace root
	Name   string // the Dagger module's name
	Type   string // the Go type of the module
	Locked bool   // whether env.yaml pins Wolfi packages, which the lock holds
	Base   string // the directory of the module that pins wolfi-base and locks the build base
}

// baseModule returns the directory of the module among envs, the env.yaml
// files of src, that pins wolfi-base: the wolfi module, whose env.yaml and
// lock every other module's lock derives from, so each names them as what it
// reads. It fails when more than one pins it.
func baseModule(ctx context.Context, src *dagger.Directory, envs []string) (string, error) {
	var base string

	for _, file := range envs {
		env, err := src.File(file).Contents(ctx)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file, err)
		}

		if !pinsSetter([]byte(env), wolfios.BaseSetter) {
			continue
		}

		if base != "" {
			return "", fmt.Errorf("%s and %s both pin ${%s}", path.Join(base, envFile), file,
				wolfios.BaseSetter)
		}

		base = path.Dir(file)
	}

	return base, nil
}

// lockCode returns lock.gen.go for the Dagger module manifest names, whose
// env.yaml is env, at file, or nothing when env pins wolfi-base, whose module
// locks its own packages. base is the directory of that module, whose env.yaml
// and lock the module's lock is derived from; a module that pins Wolfi
// packages fails without one.
func lockCode(file string, manifest, env []byte, base string) (string, error) {
	if pinsSetter(env, wolfios.BaseSetter) {
		return "", nil
	}

	packages, err := wolfios.Packages(env)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return "", err
	}

	var m struct {
		Name string `toml:"name"`
	}
	// Lenient: Dagger owns dagger-module.toml's keys, and this reads only the ones it needs.
	if err := toml.Unmarshal(manifest, &m); err != nil || m.Name == "" {
		return "", fmt.Errorf("%s names no module: %w", moduleFile, err)
	}

	if len(packages) > 0 && base == "" {
		return "", fmt.Errorf("%s pins Wolfi packages, but no module pins ${%s}",
			file, wolfios.BaseSetter)
	}

	return render("lock.gen.go.tmpl", moduleLock{
		File: file, Name: m.Name, Type: daggername.MainObject(m.Name), Locked: len(packages) > 0,
		Base: base,
	})
}

// pinsSetter reports whether env pins anything by setter.
func pinsSetter(env []byte, setter string) bool {
	for line := range strings.Lines(string(env)) {
		pins, _ := khrespins.Parse(line)
		for i := range pins {
			if pins[i].Setter == setter {
				return true
			}
		}
	}

	return false
}

// bySetter orders pins by their setters.
func bySetter(a, b pinnedHash) int {
	return strings.Compare(a.Setter, b.Setter)
}
