// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins writes each module's pins as Go, from its env.yaml, and the lock of the
// Wolfi packages it pins there or in Go, for the module's Pins generator, from any tree.
package pins

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"go/token"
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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

const (
	// File is the Go file Edits writes beside each module's env.yaml. A module that
	// pins its tools as Go constants, in a pinned.go, has none.
	File = "pins.gen.go"
	// LockFile is the Go file Edits writes beside the pins of each Dagger
	// module, with the lock of the Wolfi packages it installs and its generator.
	LockFile = "lock.gen.go"
	// goModFile is the name of a Go module's manifest.
	goModFile = "go.mod"
)

// Files is what Generator reads, each env.yaml and pinned.go and the go.mod,
// dagger-module.toml and tool.yaml beside it, and writes: the Go files beside each of a Go module.
var Files = declaration.Files{
	Inputs: slices.Concat(khrespins.ModuleFiles, []string{
		"**/" + goModFile, "**/" + manifest.File, "**/" + cli.File,
	}),
	Outputs: []declaration.Output{
		{
			Kind: declaration.Exclusive, Beside: "**/" + khrespins.EnvFile,
			Paths: []string{File, LockFile},
		},
		{
			Kind: declaration.Exclusive, Beside: "**/" + khrespins.GoFile,
			Paths: []string{File, LockFile},
		},
	},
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

// module is a Go module that pins its tools, and the file it pins them in.
type module struct {
	dir, file, contents string

	// pins are the pins the file marks.
	pins []marker.Pin
}

// inGo reports whether m pins its tools as Go constants.
func (m *module) inGo() bool { return path.Base(m.file) == khrespins.GoFile }

// Edits returns the edits that write File and LockFile beside each env.yaml of a
// Go module of t and LockFile beside each pinned.go, and that remove a File or a
// LockFile whose module needs none.
func Edits(ctx context.Context, t tree.Tree) (tree.Edits, error) {
	modules, base, err := modulesOf(ctx, t)
	if err != nil {
		return nil, err
	}

	var edits tree.Edits

	for i := range modules {
		m := &modules[i]
		// Go reads the constants of a pinned.go as they are.
		pins := tree.Remove(path.Join(m.dir, File))

		if !m.inGo() {
			code, err := pinsCode(m.file, []byte(m.contents))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.file, err)
			}

			pins = tree.Write(path.Join(m.dir, File), code)
		}

		lock, err := lockEdit(ctx, t, m, base)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.file, err)
		}

		edits = append(edits, pins, lock)
	}

	return edits, nil
}

// modulesOf returns the Go modules of t that pin their tools, by the files they pin them
// in, and base, the file that pins wolfi-base: the wolfi module's, whose pins and lock
// every other module's lock derives from, so each names them as what it reads. base is
// empty when none pins it. It fails when more than one does, and on a module that pins
// its tools in both forms, of which each would have a lock of its own.
func modulesOf(ctx context.Context, t tree.Tree) (modules []module, base string, err error) {
	for _, pattern := range khrespins.ModuleFiles {
		files, err := t.Glob(ctx, pattern)
		if err != nil {
			return nil, "", err
		}

		for _, file := range files {
			m := module{dir: path.Dir(file), file: file}

			if m.contents, err = t.Contents(ctx, file); err != nil {
				return nil, "", err
			}

			if m.pins, err = marker.Read(file, m.contents); err != nil {
				return nil, "", err
			}

			_, pinsBase, err := wolfios.Base(m.pins)
			if err != nil {
				return nil, "", fmt.Errorf("%s: %w", file, err)
			}

			if pinsBase {
				if base != "" {
					return nil, "", fmt.Errorf("%s and %s both pin %s", base, file, wolfios.BaseSetter)
				}

				base = file
			}

			// Only a Go module's code reads the file.
			isModule, err := t.Exists(ctx, path.Join(m.dir, goModFile))
			if err != nil {
				return nil, "", err
			}

			if !isModule {
				continue
			}

			if slices.ContainsFunc(modules, func(o module) bool { return o.dir == m.dir }) {
				return nil, "", fmt.Errorf("%s pins its tools in both %s and %s: want one",
					m.dir, khrespins.EnvFile, khrespins.GoFile)
			}

			modules = append(modules, m)
		}
	}

	return modules, base, nil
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

// lockEdit returns the edit that writes LockFile beside the pins of m, a Go module of
// t, when the module is a Dagger module, and the one that removes it otherwise. base is
// the file that pins wolfi-base: the module that provides the image locks its own
// packages, so it gets one only for the names of what a pinned.go pins.
func lockEdit(ctx context.Context, t tree.Tree, m *module, base string) (tree.Edit, error) {
	target, manifestFile := path.Join(m.dir, LockFile), path.Join(m.dir, manifest.File)

	isDagger, err := t.Exists(ctx, manifestFile)
	if err != nil {
		return tree.Edit{}, err
	}

	if !isDagger || m.file == base && !m.inGo() {
		return tree.Remove(target), nil
	}

	contents, err := t.Contents(ctx, manifestFile)
	if err != nil {
		return tree.Edit{}, err
	}

	isTool, err := t.Exists(ctx, path.Join(m.dir, cli.File))
	if err != nil {
		return tree.Edit{}, err
	}

	code, err := lockCode(m, manifestFile, contents, base, isTool)
	if err != nil {
		return tree.Edit{}, err
	}

	return tree.Write(target, code), nil
}

// moduleLock is what lock.gen.go.tmpl is rendered with.
type moduleLock struct {
	File     string // the file of the module's pins, from the workspace root
	PinsFile string // its name
	Name     string // the Dagger module's name
	Type     string // the Go type of the module
	Locked   bool   // whether the file pins Wolfi packages, which the lock holds
	Base     string // the file of the module that pins wolfi-base, from the workspace root
	BaseFile string // its name
	BaseDir  string // its directory, which has the lock of the build base
	IsBase   bool   // whether File is Base, whose module locks its own packages

	// InGo is true for a module that pins its tools as Go constants. Constants are then
	// the Wolfi packages it pins, by name, each by the constant of its version.
	InGo      bool
	Constants []constant

	// Assets are the GitHub release assets a tool module pins, by file name, each by the
	// constant of its tag and digest.
	Assets []constant
}

// constant is a Wolfi package or a release asset and the name of the Go constant that
// pins it.
type constant struct {
	Of, Name string
}

// lockCode returns lock.gen.go for m, the Dagger module that manifestContents, its
// manifest at manifestFile, names. base is the file that pins wolfi-base, which the
// module's lock is derived from; a module that pins Wolfi packages fails without one.
// isTool is whether m is a tool module, whose generated code installs release assets by
// their names.
func lockCode(
	m *module, manifestFile, manifestContents, base string, isTool bool,
) (string, error) {
	packages, err := wolfios.PackagesOf(m.pins)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return "", err
	}

	name, err := manifest.Name(manifestFile, manifestContents)
	if err != nil {
		return "", err
	}

	if len(packages) > 0 && base == "" {
		return "", fmt.Errorf("%s pins Wolfi packages, but no module pins %s",
			m.file, wolfios.BaseSetter)
	}

	lock := moduleLock{
		File: m.file, PinsFile: path.Base(m.file), Name: name, Type: daggername.MainObject(name),
		Locked: len(packages) > 0, Base: base, BaseFile: path.Base(base),
		BaseDir: path.Dir(base), IsBase: m.file == base, InGo: m.inGo(),
	}

	if lock.InGo {
		if lock.Constants, err = constantsOf(m.pins, wolfios.Pinned); err != nil {
			return "", err
		}
	}

	if lock.InGo && isTool {
		if lock.Assets, err = constantsOf(m.pins, releaseAsset); err != nil {
			return "", err
		}
	}

	return generated.Go(templates, "lock.gen.go.tmpl", lock)
}

// releaseAsset returns the file name of the GitHub release asset pin pins, and false for
// any other pin.
func releaseAsset(pin *marker.Pin) (string, bool) {
	_, name, ok := pin.ReleaseFile()

	return name, ok
}

// constantsOf returns what pins, those of a pinned.go, mark that named names, sorted by
// that name. It fails on one that is not a constant of its own, which no other file could
// name.
func constantsOf(
	pins []marker.Pin, named func(pin *marker.Pin) (name string, ok bool),
) ([]constant, error) {
	var constants []constant

	for i := range pins {
		name, ok := named(&pins[i])
		if !ok {
			continue
		}

		if !token.IsIdentifier(pins[i].Symbol) {
			return nil, fmt.Errorf("line %d: %s is pinned by %q, want a constant",
				pins[i].Line, name, pins[i].Symbol)
		}

		constants = append(constants, constant{Of: name, Name: pins[i].Symbol})
	}

	slices.SortFunc(constants, func(a, b constant) int {
		return strings.Compare(a.Of, b.Of)
	})

	return constants, nil
}

// bySetter orders pins by their setters.
func bySetter(a, b pinnedHash) int {
	return strings.Compare(a.Setter, b.Setter)
}
