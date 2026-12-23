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

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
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
// in its module's directory since that release make of it. A release older than
// the markers has none, so against it no default is excused.
//
// Its receipt names the release it compared against and the modules it
// compared. The newest release is the newest tag matching refs/tags/v*, as the
// release module finds it. A repository with no tag at all has not released,
// so nothing can break: the check passes, and its receipt notes that nothing
// was compared. One whose tags match none, such as per-module tags
// (path/v1.2.3) or tags without the v, cannot run, naming the pattern, since
// passing would claim its interfaces were compared when none were.
// +check
func (*ConventionalcommitsOrgValidate) DaggerInterfaces(
	ctx context.Context, ws *dagger.Workspace,
) error {
	// The check resolves what it reads through its own declaration, and
	// interfacesReceipt judges what it was given.
	scoped := daggerInterfacesFiles.Workspace(ws)

	run, err := interfacesReceipt(ctx, scoped, daggerInterfacesFiles.Git(ws).Head(),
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

// releasePattern is the pattern the release module finds the newest release
// by.
const releasePattern = "refs/tags/v*"

// interfacesReceipt returns DaggerInterfaces' receipt for the workspace ws, whose
// HEAD is head and whose sources are src, and why it could not run, if it
// could not.
func interfacesReceipt(
	ctx context.Context, ws *dagger.Workspace, head *dagger.GitRef, src *dagger.Directory,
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

	repo := head.AsRepository()

	if previous == "" {
		tags, tagsErr := repo.Tags(ctx)
		if tagsErr != nil {
			return run, fmt.Errorf("list tags: %w", tagsErr)
		}

		return run, unreleased(run, tags)
	}

	message, err := headMessage(ctx, head)
	if err != nil {
		return run, err
	}

	parents, err := head.TargetCommit().ParentSHAs(ctx)
	if err != nil {
		return run, fmt.Errorf("read HEAD's parents: %w", err)
	}

	base, err := readAt(ctx, repo.Tag(previous).AsWorkspace(), repo.Tag(previous).Tree())
	if err != nil {
		return run, fmt.Errorf("%s: %w", previous, err)
	}

	var before []compatibility.Break

	if len(parents) > 0 {
		parent := repo.Ref(parents[0])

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

	judge(run, previous, message, before, base.breaks(&now))

	return run, nil
}

// unreleased fills run for a repository whose tags, all of them, hold no
// release: with no tag at all it has not released, so it passes with a note
// that nothing was compared; with tags, none matching releasePattern, it
// returns why it cannot run.
func unreleased(run *sarif.Run, tags []string) error {
	if len(tags) > 0 {
		shown := tags[:min(len(tags), 3)]

		return fmt.Errorf("no tag matches %s, by which the newest release is found: "+
			"this repository has %d tags (%s), so no interface was compared",
			releasePattern, len(tags), strings.Join(shown, ", "))
	}

	// It reads no file: what it examined is the repository's tags, the input it
	// declares, as the outcome package's rule for such a check says.
	outcome.Reported(run, outcome.KindGitRefs, "refs/tags")
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true).AddToolExecutionNotification(
		sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID("no-release")).
			WithMessage(sarif.NewTextMessage("no tag at all, so no release: " +
				"nothing was compared, and nothing can break")))

	return nil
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

// judge fills run with each break of a Dagger interface since previous, the
// newest release, that now, the breaks from HEAD, shows and before, those
// from its first parent, does not, unless message, HEAD's, is marked breaking.
func judge(run *sarif.Run, previous, message string, before, now []compatibility.Break) {
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true)

	if change, ok := release.Parse(release.Commit{Message: message}); ok && change.Breaking {
		return
	}

	judged := make(map[compatibility.Break]bool, len(before))
	for _, b := range before {
		judged[b] = true
	}

	for _, b := range now {
		if !judged[b] {
			run.Results = append(run.Results, sarif.NewRuleResult("unmarked-break").
				WithMessage(sarif.NewTextMessage(fmt.Sprintf("%s since %s, but HEAD's "+
					"message is not marked breaking: mark it, with ! or a BREAKING CHANGE "+
					"footer, so the release notes list the break", b, previous))))
		}
	}
}

// setterMoved returns whether pins moved a default of a module, given the
// marked pins at the newest release and now: whether replacing, in the
// default's old value, what each pin in the module's directory held then with
// what it holds now gives the new value. A pin is the same one when its package
// and the last key that names it are, so two versions of one package, each
// under a key of its own, move apart.
func setterMoved(were, are []marker.Pin) compatibility.SetterMoved {
	then := make(map[[2]string]*marker.Pin, len(were))
	for i := range were {
		then[identity(&were[i])] = &were[i]
	}

	return func(dir, was, is string) bool {
		moves := map[string]string{}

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
