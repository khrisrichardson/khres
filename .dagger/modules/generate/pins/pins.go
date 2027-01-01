// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins lists what each module's pinned.go pins, by name, and writes the lock
// generator of its Wolfi packages, for the module's Pins generator, from any tree.
package pins

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"go/token"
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
	// LockFile is the Go file Edits writes beside the pinned.go of each Dagger
	// module, with the lock of the Wolfi packages it installs and its generator.
	LockFile = "lock.gen.go"
	// pinsPattern matches the files the modules pin their tools in.
	pinsPattern = "**/" + khrespins.GoFile
	// name is the name of Generator, which the first line of each LockFile has.
	name = "generate/pins"
	// goModFile is the name of a Go module's manifest.
	goModFile = "go.mod"
)

// Files is what Generator reads, each pinned.go and the go.mod, dagger-module.toml and
// tool.yaml beside it, and writes: the LockFile beside each of a Dagger module.
var Files = declaration.Files{
	Inputs: []string{
		pinsPattern, "**/" + goModFile, "**/" + manifest.File, "**/" + cli.File,
	},
	Outputs: []declaration.Output{
		{Kind: declaration.Exclusive, Beside: pinsPattern, Paths: []string{LockFile}},
	},
}

// Generator is the generator of each module's LockFile.
var Generator = &checks.Generator{
	Name:  name,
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
	dir, file string

	// pins are the pins the file marks.
	pins []marker.Pin
}

// Edits returns the edits that write LockFile beside each pinned.go of a Dagger module
// of t, and that remove one Edits wrote from a Go module that is none.
func Edits(ctx context.Context, t tree.Tree) (tree.Edits, error) {
	modules, base, err := modulesOf(ctx, t)
	if err != nil {
		return nil, err
	}

	edits := make(tree.Edits, 0, len(modules))

	for i := range modules {
		locks, err := lockEdits(ctx, t, &modules[i], base)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", modules[i].file, err)
		}

		edits = append(edits, locks...)
	}

	return edits, nil
}

// modulesOf returns the Go modules of t that pin their tools, by the files they pin them
// in, and base, the file that pins wolfi-base: the wolfi module's, whose pins and lock
// every other module's lock derives from, so each names them as what it reads. base is
// empty when none pins it. It fails when more than one does.
func modulesOf(ctx context.Context, t tree.Tree) (modules []module, base string, err error) {
	files, err := t.Glob(ctx, pinsPattern)
	if err != nil {
		return nil, "", err
	}

	for _, file := range files {
		m := module{dir: path.Dir(file), file: file}

		contents, err := t.Contents(ctx, file)
		if err != nil {
			return nil, "", err
		}

		if m.pins, err = marker.Read(file, contents); err != nil {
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

		if isModule {
			modules = append(modules, m)
		}
	}

	return modules, base, nil
}

// lockEdits returns the edit that writes LockFile beside the pins of m, a Go module of
// t, when the module is a Dagger module, and otherwise the one that removes it, if it is
// there and its first line says that this generator wrote it. base is the file that pins
// wolfi-base: the module that provides the image locks its own packages, so its LockFile
// only lists them.
func lockEdits(ctx context.Context, t tree.Tree, m *module, base string) (tree.Edits, error) {
	target, manifestFile := path.Join(m.dir, LockFile), path.Join(m.dir, manifest.File)

	isDagger, err := t.Exists(ctx, manifestFile)
	if err != nil {
		return nil, err
	}

	if !isDagger {
		var wrote bool

		wrote, err = holds(ctx, t, target, func(contents string) bool {
			return strings.HasPrefix(contents, "// Code generated by "+name+" ")
		})
		if err != nil || !wrote {
			return nil, err
		}

		return tree.Edits{tree.Remove(target)}, nil
	}

	contents, err := t.Contents(ctx, manifestFile)
	if err != nil {
		return nil, err
	}

	isTool, err := holds(ctx, t, path.Join(m.dir, cli.File), cli.IsRecord)
	if err != nil {
		return nil, err
	}

	code, err := lockCode(m, manifestFile, contents, base, isTool)
	if err != nil {
		return nil, err
	}

	return tree.Edits{tree.Write(target, code)}, nil
}

// holds reports whether t has file, and is says so of its contents.
func holds(
	ctx context.Context, t tree.Tree, file string, is func(contents string) bool,
) (bool, error) {
	there, err := t.Exists(ctx, file)
	if err != nil || !there {
		return false, err
	}

	contents, err := t.Contents(ctx, file)
	if err != nil {
		return false, err
	}

	return is(contents), nil
}

// moduleLock is what lock.gen.go.tmpl is rendered with.
type moduleLock struct {
	File    string // the module's pinned.go, from the workspace root
	Name    string // the Dagger module's name
	Type    string // the Go type of the module
	Base    string // the pinned.go that pins wolfi-base, from the workspace root
	BaseDir string // its directory, which has the lock of the build base
	IsBase  bool   // whether File is Base, whose module locks its own packages

	// Packages are the Wolfi packages the module pins, by name, each by the constant of
	// its version. The lock holds them.
	Packages []constant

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
		File: m.file, Name: name, Type: daggername.MainObject(name),
		Base: base, BaseDir: path.Dir(base), IsBase: m.file == base,
	}

	if lock.Packages, err = constantsOf(m.pins, wolfios.Pinned); err != nil {
		return "", err
	}

	if isTool {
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
