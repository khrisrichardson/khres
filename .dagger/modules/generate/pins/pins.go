// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins writes each module's pins as Go, from its env.yaml, for the
// module's Pins generator, from any tree.
package pins

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"text/template"

	"dagger/generate/generated"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	daggername "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

const (
	// File is the Go file Edits writes beside each module's env.yaml.
	File = "pins.gen.go"
	// LockFile is the Go file Edits writes beside the env.yaml of each Dagger
	// module, with the lock of the Wolfi packages it installs and its generator.
	LockFile = "lock.gen.go"
	// goModFile is the name of a Go module's manifest.
	goModFile = "go.mod"
)

// Files is what Generator reads, each env.yaml and the go.mod and dagger-module.toml
// beside it, and writes: the Go files beside each env.yaml of a Go module.
var Files = declaration.Files{
	Inputs: []string{"**/" + khrespins.EnvFile, "**/" + goModFile, "**/" + manifest.File},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Beside: "**/" + khrespins.EnvFile,
		Paths: []string{File, LockFile},
	}},
}

// Generator is the generator of each module's pins as Go.
var Generator = &checks.Generator{
	Name:  "generate/pins",
	Files: model.Files(Files),
	Edits: func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		return Edits(ctx, place.Tree)
	},
}

//go:embed *.tmpl
var files embed.FS

// templates holds the template of each file Edits writes, by name.
var templates = template.Must(template.ParseFS(files, "*.tmpl"))

// Edits returns the edits that write File and LockFile beside each env.yaml of a
// Go module of t, and that remove a LockFile whose module needs none.
func Edits(ctx context.Context, t tree.Tree) (tree.Edits, error) {
	envs, err := t.Glob(ctx, "**/"+khrespins.EnvFile)
	if err != nil {
		return nil, err
	}

	base, err := baseModule(ctx, t, envs)
	if err != nil {
		return nil, err
	}

	var edits tree.Edits

	for _, file := range envs {
		dir := path.Dir(file)

		// Only a Go module's code reads the file.
		module, err := t.Exists(ctx, path.Join(dir, goModFile))
		if err != nil {
			return nil, err
		}

		if !module {
			continue
		}

		env, err := t.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		code, err := pinsCode(file, []byte(env))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		lock, err := lockEdit(ctx, t, file, []byte(env), base)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		edits = append(edits, tree.Write(path.Join(dir, File), code), lock)
	}

	return edits, nil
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

	return generated.Go(templates, "pins.gen.go.tmpl", p)
}

// lockEdit returns the edit that writes LockFile beside file, the env.yaml env
// of a Go module of t, when the module is a Dagger module that does not provide
// wolfi-base, and the one that removes it otherwise.
func lockEdit(
	ctx context.Context, t tree.Tree, file string, env []byte, base string,
) (tree.Edit, error) {
	dir := path.Dir(file)
	target, manifestFile := path.Join(dir, LockFile), path.Join(dir, manifest.File)

	module, err := t.Exists(ctx, manifestFile)
	if err != nil {
		return tree.Edit{}, err
	}

	if !module {
		return tree.Remove(target), nil
	}

	contents, err := t.Contents(ctx, manifestFile)
	if err != nil {
		return tree.Edit{}, err
	}

	code, err := lockCode(file, manifestFile, contents, env, base)
	if err != nil {
		return tree.Edit{}, err
	}

	if code == "" {
		return tree.Remove(target), nil
	}

	return tree.Write(target, code), nil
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
// files of t, that pins wolfi-base: the wolfi module, whose env.yaml and
// lock every other module's lock derives from, so each names them as what it
// reads. It fails when more than one pins it.
func baseModule(ctx context.Context, t tree.Tree, envs []string) (string, error) {
	var base string

	for _, file := range envs {
		env, err := t.Contents(ctx, file)
		if err != nil {
			return "", err
		}

		if !pinsSetter([]byte(env), wolfios.BaseSetter) {
			continue
		}

		if base != "" {
			return "", fmt.Errorf("%s and %s both pin ${%s}", path.Join(base, khrespins.EnvFile), file,
				wolfios.BaseSetter)
		}

		base = path.Dir(file)
	}

	return base, nil
}

// lockCode returns lock.gen.go for the Dagger module that manifestContents,
// its manifest at manifestFile, names, whose env.yaml is env, at file, or
// nothing when env pins wolfi-base, whose module locks its own packages. base
// is the directory of that module, whose env.yaml and lock the module's lock
// is derived from; a module that pins Wolfi packages fails without one.
func lockCode(
	file, manifestFile, manifestContents string, env []byte, base string,
) (string, error) {
	if pinsSetter(env, wolfios.BaseSetter) {
		return "", nil
	}

	packages, err := wolfios.Packages(env)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return "", err
	}

	name, err := manifest.Name(manifestFile, manifestContents)
	if err != nil {
		return "", err
	}

	if len(packages) > 0 && base == "" {
		return "", fmt.Errorf("%s pins Wolfi packages, but no module pins ${%s}",
			file, wolfios.BaseSetter)
	}

	return generated.Go(templates, "lock.gen.go.tmpl", moduleLock{
		File: file, Name: name, Type: daggername.MainObject(name), Locked: len(packages) > 0,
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
