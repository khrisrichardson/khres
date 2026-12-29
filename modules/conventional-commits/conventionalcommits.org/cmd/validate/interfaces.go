// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/breaking"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/interfaces"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"

	"dagger/conventionalcommits-org-validate/internal/dagger"
	planner "dagger/conventionalcommits-org-validate/internal/dagger/clients/release"
)

// daggerInterfacesFiles is what DaggerInterfaces reads: the history, from
// which the release module finds the newest release and HEAD's message is
// read; the workspace's Dagger modules, whose interfaces it compares; and the
// marked pins, which tell a default an upgrade moved.
var daggerInterfacesFiles = declaration.Files{
	Inputs: pins.MarkedPatterns, DaggerModules: true, History: true,
}

// DaggerInterfaces fails when HEAD breaks a Dagger interface unmarked.
//
// It fails when HEAD's commit breaks a module's Dagger interface in a way a
// caller could break on, and its message is not marked breaking, with ! or a
// BREAKING CHANGE footer, as release.Parse reads it. A consumer calls a module
// through its Dagger functions and learns of a break from the release notes,
// which list the commits marked breaking, and from the version the mark moves.
//
// Each module's interface, as Dagger's type definitions give it, is compared
// with the one at the newest release's commit, as the release module's plan
// finds it, twice: from HEAD and from its first parent. A break HEAD shows and
// its parent does not is HEAD's own; one its parent shows already was judged
// when it landed. A merge's message is that of the commit it merges in, as
// Commits reads it. A break, as package compatibility finds one, is a removed
// or renamed module, object, function, field, argument or enum value; a
// changed argument or return type; an optional argument made required, or a
// new required argument; or a changed default. A default that holds a pin
// passes when it moves: one whose change is what the moves of the marked pins
// in its module's directory since that release make of it. A tool that is now
// installed in another form, its release's binary where it was built from source,
// say, is still the same pin, and moves its version. A release older than the
// markers has none, so against it no default is excused.
//
// Its receipt names the release it compared against and the modules it
// compared. The newest release is the newest tag matching refs/tags/v*, as the
// release module finds it. A repository with no tag at all has not released,
// so nothing can break: the check passes, and its receipt notes that nothing
// was compared. A shallow clone with no tag cannot run, since it may have left
// the tags out. One whose tags match none, such as per-module tags
// (path/v1.2.3) or tags without the v, cannot run, naming the pattern, since
// passing would claim its interfaces were compared when none were.
// +check
func (*ConventionalcommitsOrgValidate) DaggerInterfaces(
	ctx context.Context, ws *dagger.Workspace,
) error {
	// The check resolves what it reads through its own declaration, and
	// interfacesReceipt judges what it was given.
	scoped := daggerInterfacesFiles.Workspace(ws)

	run, err := interfacesReceipt(ctx, scoped, daggerInterfacesFiles.Git(ws),
		daggerInterfacesFiles.Source(ws))
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// daggerInterfaces is the name DaggerInterfaces' receipt gives the check that
// judged, which runs no tool but this module's own code.
const daggerInterfaces = "conventionalcommits-org-validate dagger-interfaces"

// interfacesReceipt returns DaggerInterfaces' receipt for the workspace ws, whose
// Git state is git and whose sources are src, and why it could not run, if it
// could not.
func interfacesReceipt(
	ctx context.Context, ws *dagger.Workspace, git *core.WorkspaceGit, src *dagger.Directory,
) (*sarif.Run, error) {
	version, err := module.Version(ctx)
	run := outcome.NewRun(daggerInterfaces, version)

	if err != nil {
		return run, err
	}

	previous, err := planner.New().Plan(ws).Previous(ctx)
	if err != nil {
		return run, err
	}

	history, err := breaking.Read(ctx, run, git, previous)
	if history == nil || err != nil {
		return run, err
	}

	base, err := readAt(ctx, history.Release.AsWorkspace(), history.Release.Tree())
	if err != nil {
		return run, fmt.Errorf("%s: %w", previous, err)
	}

	var before []compatibility.Break

	if parent := history.Parent; parent != nil {
		at, parentErr := readAt(ctx, parent.AsWorkspace(), parent.Tree())
		if parentErr != nil {
			return run, fmt.Errorf("HEAD's parent: %w", parentErr)
		}

		before = base.breaks(&at)
	}

	now, err := readAt(ctx, ws, src)
	if err != nil {
		return run, err
	}

	for _, m := range now.modules {
		outcome.Reported(run, outcome.KindDirectory, m.Dir)
	}

	breaking.Judge(run, history, before, base.breaks(&now))

	return run, nil
}

// state is what a commit gives the check: its modules' interfaces and its pins.
type state struct {
	modules []compatibility.Module
	pins    []marker.Pin
}

// readAt returns the state of ws, whose files tree holds.
func readAt(ctx context.Context, ws *core.Workspace, tree *core.Directory) (state, error) {
	modules, err := interfaces.Read(ctx, ws)
	if err != nil {
		return state{}, err
	}

	ps, err := pins.Markers(ctx, directory.Tree{Directory: tree})

	return state{modules: modules, pins: ps}, err
}

// breaks returns the breaks from s, the newest release's state, to then.
func (s *state) breaks(then *state) []compatibility.Break {
	return compatibility.Compare(s.modules, then.modules, setterMoved(s.pins, then.pins))
}

// setterMoved returns whether pins moved a default of a module, given the
// marked pins at the newest release and now: whether replacing, in the
// default's old value, what each pin in the module's directory held then with
// what it holds now gives the new value. A pin is the same one when its package
// and the last key that names it are, so two versions of one package, each
// under a key of its own, move apart. One that has no such pin now may have
// changed form, as reformed tells.
func setterMoved(were, are []marker.Pin) compatibility.SetterMoved {
	then := make(map[[2]string]*marker.Pin, len(were))
	for i := range were {
		then[identity(&were[i])] = &were[i]
	}

	return func(dir, was, is string) bool {
		moves := reformed(within(dir, were), within(dir, are))

		for i := range are {
			now := &are[i]
			if old, ok := then[identity(now)]; ok && strings.HasPrefix(now.File, dir+"/") {
				// A default may hold the whole value, which is both, or either.
				moves[old.Version] = now.Version
				moves[old.Digest] = now.Digest
			}
		}

		moved := was

		for _, old := range slices.SortedFunc(maps.Keys(moves), longestFirst) {
			if old != "" && moves[old] != "" {
				moved = strings.ReplaceAll(moved, old, moves[old])
			}
		}

		return moved != was && moved == is
	}
}

// within returns those of ps in the directory dir.
func within(dir string, ps []marker.Pin) []marker.Pin {
	return slices.DeleteFunc(slices.Clone(ps), func(p marker.Pin) bool {
		return !strings.HasPrefix(p.File, dir+"/")
	})
}

// reformed returns the version each package pinned in one module moved from and
// the one it moved to, given the module's pins then and now, in whatever form it
// is pinned: its source, say, where it was a file of its release. Another form
// changes the purl and the key of a pin, so it is not the same one, and its digest
// is of another artifact, so only the version moves.
//
// Where the pins do not tell which version moved to which, as when a package has
// more than one, or two packages moved from one version to different ones, one of
// the two is empty, which moves nothing.
func reformed(were, are []marker.Pin) map[string]string {
	moves := map[string]string{}
	now := packages(are)

	for name, then := range packages(were) {
		was, became := version(then), version(now[name])

		if other, told := moves[was]; told && other != became {
			// Two packages held one version, and a default does not say whose.
			became = ""
		}

		moves[was] = became
	}

	return moves
}

// fileName is the qualifier of a purl that names a file of the package. Any other,
// such as an image's repository_url, tells which package it is.
const fileName = "file_name"

// packages returns ps by the package each is of, whichever file of it that is.
func packages(ps []marker.Pin) map[string][]marker.Pin {
	out := map[string][]marker.Pin{}

	for i := range ps {
		name := ps[i].Purl

		if of, err := packageurl.FromString(name); err == nil {
			of.Qualifiers = slices.DeleteFunc(of.Qualifiers, func(q packageurl.Qualifier) bool {
				return q.Key == fileName
			})
			name = of.ToString()
		}

		out[name] = append(out[name], ps[i])
	}

	return out
}

// version returns the version that ps, pins of one package, all hold, or none.
func version(ps []marker.Pin) string {
	held := ""

	for i := range ps {
		if i > 0 && ps[i].Version != held {
			return ""
		}

		held = ps[i].Version
	}

	return held
}

// identity returns what tells p from every other pin of its module: its
// package, and the last key of its place, which a move keeps.
func identity(p *marker.Pin) [2]string {
	return [2]string{p.Purl, p.Symbol[strings.LastIndex(p.Symbol, ".")+1:]}
}

// longestFirst orders the longer of a and b first, so that v1.2.3-rc.1 is
// replaced before v1.2.3, which it starts with, and two as long by their text.
func longestFirst(a, b string) int {
	return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
}
