// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package installs chooses again how each tool module of a workspace installs
// its CLI, for the module's Installs generator, from any tree. What it asks of
// the world, such as whether a prebuilt form qualifies and what a binary reaches,
// is its caller's to answer, as Forms.
package installs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/tools"
)

// ErrUnqualified marks why an install form does not qualify, as distinct from a
// failure to find out.
var ErrUnqualified = errors.New("does not qualify")

// Forms is what Edits asks of a tool's prebuilt forms and of its source.
type Forms struct {
	// Qualify fills in a tool from each prebuilt form, or says why the form does
	// not qualify, by form, as an ErrUnqualified.
	Qualify map[string]func(ctx context.Context, t *tools.Tool) error
	// Fixes finds what a tool's binary in a form reaches that a release fixes.
	Fixes func(ctx context.Context, t *tools.Tool, form string) ([]Fix, error)
	// Required finds the version of each Go module a tool's pinned source
	// requires.
	Required func(ctx context.Context, t *tools.Tool) (map[string]string, error)
	// Source pins a tool to the source of its release, of which pkg is the main
	// package, as its record has it.
	Source func(ctx context.Context, t *tools.Tool, pkg string) error
	// Built finds what the Wolfi package a tool is installed from was built from,
	// of which pkg is the main package, as its record has it.
	Built func(ctx context.Context, t *tools.Tool, pkg string) (*Built, error)
}

// Built is what Wolfi built a package from, and how.
type Built struct {
	// Commit is the commit the package's SBOM names, and Tagged the one the tag of
	// the release it ships names now.
	Commit, Tagged string
	// Module is the directory of the go.mod the CLI is built in, and Main its
	// main package relative to that.
	Module, Main string
	// Version is the version Go recorded of the package's binary, and Variables are
	// the string variables its build sets.
	Version   string
	Variables map[string]string
}

// ErrCommit marks a release whose tag, record and Wolfi package do not all name one
// commit.
var ErrCommit = errors.New("not one commit")

// Fix is a vulnerability a binary reaches that a tagged release fixes, with
// the module and version that fix it, as vuln-validate's fixes finds it.
type Fix struct {
	ID, Module, Version string
}

// Edits returns the edits that write how each tool module t records in a tool.yaml
// installs its CLI now: the record's install form, and its pins in the pinned.go beside
// it. A module whose form was chosen gets the one rechoose finds, and a build from
// source that was not chosen the floors raiseSource finds. One from a Wolfi package gets
// the build for other hosts that elsewhere finds. The modules are read for sdk. formsOf
// answers for a module's tool as it stands, and log is told of what a build from source
// no longer requires.
func Edits(
	ctx context.Context, t tree.Tree, sdk tools.SDK, formsOf func(was *tools.Tool) *Forms,
	log io.Writer,
) (tree.Edits, error) {
	records, err := t.Glob(ctx, "**/"+record.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", record.File, err)
	}

	slices.Sort(records)

	var edits tree.Edits

	for _, file := range records {
		written, err := reinstall(ctx, t, sdk, file, formsOf, log)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		edits = append(edits, written...)
	}

	return edits, nil
}

// reinstall returns the edits of the tool module of t recorded at file.
func reinstall(
	ctx context.Context, t tree.Tree, sdk tools.SDK, file string,
	formsOf func(was *tools.Tool) *Forms, log io.Writer,
) (tree.Edits, error) {
	r, err := tools.ReadRecord(ctx, t, file)
	if err != nil || !r.Install.Chosen() && !builds(&r.Install) {
		return nil, err
	}

	was, pinned, err := Pinned(ctx, t, sdk, r, file)
	if err != nil {
		return nil, err
	}

	now, nowPinned, err := installedNow(ctx, r, was, pinned, formsOf(was))
	if err != nil {
		return nil, err
	}

	if now.Install == record.InstallSource {
		_, _ = fmt.Fprint(log, caughtUp(file, was, now))
	}

	var edits tree.Edits

	installed := tools.RecordOf(now, r.CLI.Pkg, r.CLI.Name, r.Install.Named).Install

	if !sameInstall(&r.Install, &installed) {
		r.Install = installed

		rec, err := record.Marshal(r)
		if err != nil {
			return nil, err
		}

		edits = append(edits, tree.Write(file, record.Header+rec))
	}

	if nowPinned != pinned {
		edits = append(edits, tree.Write(path.Join(path.Dir(file), khrespins.GoFile), nowPinned))
	}

	return edits, nil
}

// builds reports whether the module i records builds its CLI from source, for any host.
func builds(i *record.Install) bool {
	return i.Source != nil || i.Wolfi != nil
}

// stdlib is the module govulncheck names Go's standard library by.
const stdlib = "stdlib"

// reason is why a CLI is built from source: the vulnerabilities its prebuilt
// binaries reach, or, when they reach none, why no prebuilt form qualifies.
type reason struct {
	text       string
	vulnerable bool
}

// reachedBy is what the binary of tool, installed in form, was found reaching.
type reachedBy struct {
	tool  *tools.Tool
	form  string
	fixes []Fix
}

// installedNow returns how was, the tool r records, installs its CLI now, and
// pinned, its pinned.go, with the pins that takes. A form that was not chosen stays, and
// so do its pins.
func installedNow(
	ctx context.Context, r *record.Record, was *tools.Tool, pinned string, f *Forms,
) (*tools.Tool, string, error) {
	if !r.Install.Chosen() {
		now := *was

		var err error
		if was.Install == record.InstallWolfi {
			err = elsewhere(ctx, &now, r.CLI.Pkg, f)
		} else {
			_, err = raiseSource(ctx, &now, f)
		}

		if err != nil {
			return nil, "", err
		}

		return &now, pinned, nil
	}

	now, why, err := rechoose(ctx, was, r.CLI.Pkg, f)
	if err != nil {
		return nil, "", err
	}

	pinned, err = withPins(pinned, was, now, why)

	return now, pinned, err
}

// sameInstall reports whether a and b install the same way.
func sameInstall(a, b *record.Install) bool {
	x, errA := record.Marshal(&record.Record{Install: *a})
	y, errB := record.Marshal(&record.Record{Install: *b})

	return errA == nil && errB == nil && x == y
}

// rechoose returns how t, at its pinned release, installs its CLI now: the
// first of a Wolfi package and a release asset that qualifies and whose binary
// reaches no vulnerability a tagged release fixes, else a build from source,
// with the floors raiseSource finds, and why. pkg is the CLI's main package, as
// its record has it.
func rechoose(
	ctx context.Context, t *tools.Tool, pkg string, f *Forms,
) (*tools.Tool, reason, error) {
	var (
		reached       []reachedBy
		unqualifiedBy []string
	)

	for _, form := range []string{record.InstallWolfi, record.InstallRelease} {
		c := *t
		c.Floors, c.Commit = nil, ""

		err := f.Qualify[form](ctx, &c)
		if errors.Is(err, ErrUnqualified) {
			msg := strings.TrimPrefix(err.Error(), ErrUnqualified.Error()+": ")
			unqualifiedBy = append(unqualifiedBy, form+": "+msg)

			continue
		}

		if err != nil {
			return nil, reason{}, fmt.Errorf("install %s: %w", form, err)
		}

		fixes, err := f.Fixes(ctx, &c, form)
		if err != nil {
			return nil, reason{}, fmt.Errorf("install %s: %w", form, err)
		}

		if len(fixes) == 0 {
			c.Install = form

			if form == record.InstallWolfi {
				err = elsewhere(ctx, &c, pkg, f)
			}

			return &c, reason{}, err
		}

		reached = append(reached, reachedBy{&c, form, fixes})
	}

	c := *t
	c.Install = record.InstallSource

	if t.Install != record.InstallSource {
		if err := f.Source(ctx, &c, pkg); err != nil {
			return nil, reason{}, err
		}
	}

	unraised, err := raiseSource(ctx, &c, f)
	if err != nil {
		return nil, reason{}, err
	}

	if len(reached) > 0 {
		texts := make([]string, len(reached))
		for i, r := range reached {
			texts[i] = reachedReason(r.tool, r.form, confirmed(r.fixes, unraised))
		}

		return &c, reason{text: strings.Join(texts, "; "), vulnerable: true}, nil
	}

	return &c, reason{text: "no prebuilt form qualifies: " + strings.Join(unqualifiedBy, "; ")}, nil
}

// elsewhere gives t, installed from a Wolfi package, its build from source for a host
// Wolfi has no package for, of the release the package ships: at the commit Wolfi
// built the package from, with the variables that build set to say what it is, and the
// floors raiseSource finds. pkg is the CLI's main package, as its record has it.
//
// It fails with ErrCommit when the release's tag names another commit than the
// record of the same release does, or than the package was built from. A tag that
// moves is for a person to look at, so nothing is written over the record.
func elsewhere(ctx context.Context, t *tools.Tool, pkg string, f *Forms) error {
	built, err := f.Built(ctx, t, pkg)
	if err != nil {
		return fmt.Errorf("find what %s %s was built from: %w", t.Apk, t.ApkVersion, err)
	}

	if was := t.Elsewhere; was != nil && was.Ref == t.Ref && was.Commit != built.Tagged {
		return fmt.Errorf("%w: %s records %s at %s, and the tag names %s now",
			ErrCommit, record.File, t.Ref, was.Commit, built.Tagged)
	}

	if built.Commit != built.Tagged {
		return fmt.Errorf("%w: Wolfi built %s %s from %s, and the tag %s names %s",
			ErrCommit, t.Apk, t.ApkVersion, built.Commit, t.Ref, built.Tagged)
	}

	variables, err := identity(built, t.Ref)
	if err != nil {
		return fmt.Errorf("%s %s: %w", t.Apk, t.ApkVersion, err)
	}

	t.Elsewhere = &record.ElsewhereInstall{
		Ref: t.Ref, Commit: built.Commit, Module: built.Module, Main: built.Main,
		Variables: variables,
	}

	source := t.Built()
	if _, err := raiseSource(ctx, source, f); err != nil {
		return err
	}

	t.Elsewhere.Floors = source.Floors

	return nil
}

// ErrVersion marks a package whose binary does not record the release it was built
// from, so that nothing shows what a build of the same source must print.
var ErrVersion = errors.New("its binary records another version than")

// identity returns those of the variables the build of a package set that say what was
// built: the release tag names, its commit, whole or shortened, or when. What else a
// build sets, such as its platform, a path or the state of its checkout, is true of that
// build alone. It fails with ErrVersion when neither a variable nor the version Go
// recorded, which a build of the tag records too, holds the release.
func identity(built *Built, tag string) (map[string]string, error) {
	const (
		shortest = 7
		// dirty is what Go adds to the version of a build in a changed checkout.
		dirty = "+dirty"
	)

	kept, versioned := map[string]string{}, strings.TrimSuffix(built.Version, dirty) == tag

	for name, value := range built.Variables {
		_, notDate := time.Parse(time.RFC3339, value)
		version := strings.TrimPrefix(value, "v") == strings.TrimPrefix(tag, "v")
		short := len(value) >= shortest && strings.HasPrefix(built.Commit, value)

		if version || short || notDate == nil {
			kept[name] = value
		}

		versioned = versioned || version
	}

	if !versioned {
		return nil, fmt.Errorf("%w %s: %s, with the variables %q",
			ErrVersion, tag, built.Version, built.Variables)
	}

	return kept, nil
}

// confirmed returns those of found, what a prebuilt binary was found reaching,
// that unraised, what the build from source reaches with no floor, has too, or
// found when none is. A prebuilt binary often has no symbol table, and then a
// scan finds more than it reaches, so what the source confirms is what to say.
func confirmed(found, unraised []Fix) []Fix {
	var both []Fix

	for _, f := range found {
		if slices.ContainsFunc(unraised, func(u Fix) bool { return u.ID == f.ID }) {
			both = append(both, f)
		}
	}

	if len(both) == 0 {
		return found
	}

	return both
}

// sourceScans bounds how often raiseSource builds and scans a CLI. A floor
// brings in what its release requires, which may reach a vulnerability in turn,
// so a second scan is common, and a fifth means something else is wrong.
const sourceScans = 5

// raiseSource gives t, built from source, the floors that build needs, from
// none: it scans the binary and raises what its findings name, until a scan
// names no more. The build itself says what it needs. A prebuilt binary may be
// built with other dependencies, a CLI none of whose prebuilt forms qualifies
// has none, and a floor from an earlier release may be below what this one
// uses. What a scan still finds with every floor in place, such as a
// vulnerability in Go's standard library, no floor fixes, and is not
// raiseSource's to refuse. Each build has what t's record says it requires, but
// for what the pinned source has come to require itself. It returns what the
// first scan finds, of the build with no floor. A scan that fails gives t no
// floors to write, but an error.
func raiseSource(ctx context.Context, t *tools.Tool, f *Forms) (unraised []Fix, err error) {
	if t.Requires, err = stillRequired(ctx, t, f); err != nil {
		return nil, err
	}

	floors := map[string]string{}

	for i := range sourceScans {
		t.Floors = nil
		if len(floors) > 0 {
			t.Floors = maps.Clone(floors)
		}

		fixes, err := f.Fixes(ctx, t, record.InstallSource)
		if err != nil {
			return nil, fmt.Errorf("scan the build from source: %w", err)
		}

		if i == 0 {
			unraised = fixes
		}

		raise(floors, fixes)

		if maps.Equal(floors, t.Floors) {
			return unraised, nil
		}
	}

	return nil, fmt.Errorf("its build from source still needs higher floors after %d scans: %v",
		sourceScans, floors)
}

// stillRequired returns what t's record says its build requires, less each Go
// module its pinned source requires at that version or a later one: raising it
// would do nothing, or lower it.
func stillRequired(ctx context.Context, t *tools.Tool, f *Forms) (map[string]string, error) {
	if len(t.Requires) == 0 {
		return t.Requires, nil
	}

	required, err := f.Required(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("read what the source requires: %w", err)
	}

	still := maps.Clone(t.Requires)
	maps.DeleteFunc(still, func(module, version string) bool {
		return semver.Compare(required[module], version) >= 0
	})

	return still, nil
}

// caughtUp says, one line for each, which Go modules the record at file no
// longer requires, given what its tool required and what it does now, both
// built from source.
func caughtUp(file string, was, now *tools.Tool) string {
	var b strings.Builder

	for _, module := range slices.Sorted(maps.Keys(was.Requires)) {
		if _, ok := now.Requires[module]; !ok {
			fmt.Fprintf(&b, "%s: dropped requires %s %s: the source pinned at %s requires that "+
				"or later itself\n", file, module, was.Requires[module], now.Ref)
		}
	}

	return b.String()
}

// raise raises floors, by module, to each fix's version: the least each module
// may be built at to reach none of them. Go's standard library is no module a
// build can raise; a build from source uses the workspace's Go.
func raise(floors map[string]string, fixes []Fix) {
	for _, f := range fixes {
		if f.Module == stdlib {
			continue
		}

		if v, ok := floors[f.Module]; !ok || semver.Compare(f.Version, v) > 0 {
			floors[f.Module] = f.Version
		}
	}
}

// reachedReason says which vulnerabilities t's binary, installed in form,
// reaches, and what fixes them, as in "its v1.14.8 release reaches
// GO-2026-7051 and GO-2026-7052, which golang.org/x/net v0.64.0 fixes".
func reachedReason(t *tools.Tool, form string, fixes []Fix) string {
	what := "its " + t.Ref + " release"
	if form == record.InstallWolfi {
		what = "its Wolfi package " + t.Apk + " " + t.ApkVersion
	}

	var ids []string

	byModule := map[string]string{}

	for _, f := range fixes {
		if !slices.Contains(ids, f.ID) {
			ids = append(ids, f.ID)
		}

		if v, ok := byModule[f.Module]; !ok || semver.Compare(f.Version, v) > 0 {
			byModule[f.Module] = f.Version
		}
	}

	var by []string

	for _, m := range slices.Sorted(maps.Keys(byModule)) {
		if m == stdlib {
			by = append(by, "Go "+strings.TrimPrefix(byModule[m], "v"))

			continue
		}

		by = append(by, m+" "+byModule[m])
	}

	verb := "fixes"
	if len(by) > 1 {
		verb = "fix"
	}

	return what + " reaches " + series(ids) + ", which " + series(by) + " " + verb
}

// series joins items as prose: "a", "a and b", "a, b and c".
func series(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}

	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
