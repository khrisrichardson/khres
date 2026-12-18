// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package declaration declares what a check or generator of this workspace's
// Dagger modules reads and writes: its Files, the outputs it writes whole or
// shares, and the parts of a shared file it owns. It is the model package's
// declaration with the methods that read the workspace through Dagger: the
// Files a module declares are the model's, and each name of the model a
// declaration calls is here too, so a module declares its files through this
// package alone.
//
// It imports no other package of this workspace but the model, so a module
// that declares its files builds against nothing of the engine's reading of
// the workspace.
package declaration

import (
	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
)

// Files is what a generator reads and what it writes, as model.Files
// declares it, with the methods that read the workspace through Dagger. The
// model reads model.Files, which a Files converts to.
type Files model.Files

// AllFiles is every file of the workspace.
var AllFiles = model.AllFiles

const (
	// GoSources are the workspace's Go files.
	GoSources = model.GoSources
	// GoMods are the workspace's go.mod files.
	GoMods = model.GoMods
	// GoSums are the workspace's go.sum files.
	GoSums = model.GoSums
	// Config is the workspace's Dagger configuration.
	Config = model.Config
)

// ShellBlockLanguages are the languages a fenced block of Markdown names when
// it holds a shell script.
var ShellBlockLanguages = model.ShellBlockLanguages

// GoModFiles are each Go module's go.mod and go.sum.
var GoModFiles = model.GoModFiles

// ModuleConfig is the modules' configuration: the workspace's and each
// module's own.
var ModuleConfig = model.ModuleConfig

// ModuleFiles are what reading the workspace's modules reads: their
// configuration and their code.
var ModuleFiles = model.ModuleFiles

// Source returns the files of ws that f reads or writes, but .git and what
// .gitignore ignores: all a check or generator that declares f may read.
func (f Files) Source(ws *core.Workspace) *core.Directory {
	return ws.Directory("/", core.WorkspaceDirectoryOpts{
		Include:   f.Read(),
		Exclude:   []string{".git"},
		Gitignore: true,
	})
}

// Read returns the patterns of the files f reads: its Inputs, and the paths of
// its Outputs.
func (f Files) Read() []string {
	return model.Files(f).Read()
}

// InDir returns f with the paths of its outputs in its module joined to dir,
// the directory of the module that declares f.
func (f Files) InDir(dir string) Files {
	return Files(model.Files(f).InDir(dir))
}

// Artifacts returns the workspace's modules' artifacts, such as their checks and
// generators, for one that declares DaggerModules.
func (Files) Artifacts(ws *core.Workspace) *core.Artifacts {
	return ws.Artifacts()
}

// Git returns the workspace's Git repository, for one that declares History.
func (Files) Git(ws *core.Workspace) *core.WorkspaceGit {
	return ws.Git()
}

// Workspace returns ws, for one that reads or writes what it declares, such
// as dagger.toml, through Dagger's Workspace API.
func (Files) Workspace(ws *core.Workspace) *core.Workspace {
	return ws
}

// WithUpdatedLock returns ws with its lock file brought up to date, for one
// that declares DaggerModules and writes the lock file.
func (Files) WithUpdatedLock(
	ws *core.Workspace, opts ...core.WorkspaceWithUpdatedLockOpts,
) *core.Workspace {
	return ws.WithUpdatedLock(opts...)
}

// OutputKind is how an Output owns the files it names, as COSI's output kinds
// own resources.
type OutputKind = model.OutputKind

const (
	// Exclusive owns each file it names whole: no other output names it.
	Exclusive = model.Exclusive
	// Shared owns one part of each file it names, which other outputs may name
	// for parts of their own.
	Shared = model.Shared
)

// Output is files a generator writes: whole, or a part of each.
type Output = model.Output

// Part is a part of a file that a Shared output owns.
type Part = model.Part

// PartKind is what a kind of part means.
type PartKind = model.PartKind

// Masked is a file's text with what a part owns replaced by Owned, and what it
// owns.
type Masked = model.Masked

// Value is one thing a part owns of a file, by its name, with its content.
type Value = model.Value

// Owned is the text that stands for a part's content once masked, which a
// kind's Mask writes in its place.
const Owned = model.Owned

// KeepsEachValue reports whether every value in both was and is has the same
// content in each, though is may have gained a value or lost one.
func KeepsEachValue(was, is []Value) bool {
	return model.KeepsEachValue(was, is)
}

// Attributes is the .gitattributes WithoutGenerated reads which files are
// generated from.
const Attributes = model.Attributes

// YAMLFiles are the patterns of the workspace's YAML files.
var YAMLFiles = model.YAMLFiles
