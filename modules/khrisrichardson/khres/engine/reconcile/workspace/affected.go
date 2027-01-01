// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Affected is what a change affects of a reconcile, found before anything runs.
type Affected struct {
	// Generators are the generators the change affects itself, sorted, but
	// those that run only with the network, as a reconcile without it leaves
	// them. What they write may affect more.
	Generators []string
	// Reasons holds, for each of Generators, the paths of the change that affected it,
	// sorted: those among what it reads, of its code, or that a setting gives it. One that
	// every change affects, since a setting is what another module makes, may have none.
	Reasons map[string][]string
	// Modules are the directories of the modules whose code the change
	// affects, sorted: the modules whose SDK code is generated again.
	Modules []string
	// Bindings are the directories of the modules, of those Modules leaves
	// out, whose SDK code is generated again though their own code did not
	// change, sorted: those that use one of Modules as a client, directly or
	// through another, since a client's bindings record where in its code each
	// function is.
	Bindings []string
	// Every, when set, is why the SDK code of every module is generated,
	// whatever modules' code the change affects.
	Every string
	// Of is how many modules the workspace has.
	Of int
	// Through is the directory, of those the change touches, that affects the
	// code of the most modules, and Most is how many it affects.
	Through string
	Most    int
}

// AffectedBy returns what change affects of a reconcile of ws: the generators it
// affects, as a reconcile affects them, the modules whose code it affects, as a
// generator's code is found, and the modules that use those as clients. A
// change to the SDK code an SDK's generator writes affects no module,
// since what it was generated from affects them.
func AffectedBy(ctx context.Context, ws *core.Workspace, change *core.Changeset) (Affected, error) {
	l := &live{ws: ws}

	gens, err := l.Generators(ctx)
	if err != nil {
		return Affected{}, err
	}

	affected, err := reconcile.Affected[*core.Changeset](ctx, l, change, gens)
	if err != nil {
		return Affected{}, err
	}

	set, err := l.settings(ctx, change)
	if err != nil {
		return Affected{}, err
	}

	source := l.source()

	code, err := directory.ModuleCode(ctx, source)
	if err != nil {
		return Affected{}, err
	}

	byModule, err := changedCode(ctx, l, change.Filter(core.ChangesetFilterOpts{
		Exclude: generatedCode(declarations.Builtins()),
	}), code)
	if err != nil {
		return Affected{}, err
	}

	r := Affected{Of: len(code), Reasons: map[string][]string{}}

	for _, name := range affected {
		g := gens[name]
		if g.Files.Network && !g.Files.OnChange {
			continue
		}

		paths, pathsErr := l.paths(ctx, change, g.AffectedBy())
		if pathsErr != nil {
			return Affected{}, fmt.Errorf("%s: %w", name, pathsErr)
		}

		given, _ := set.given(name)
		paths = append(paths, given...)
		slices.Sort(paths)

		r.Generators = append(r.Generators, name)
		r.Reasons[name] = slices.Compact(paths)
	}

	for dir, paths := range byModule {
		if len(paths) > 0 {
			r.Modules = append(r.Modules, dir)
		}
	}

	slices.Sort(r.Modules)
	r.Through, r.Most = through(byModule)

	if r.Bindings, r.Every, err = l.generated(ctx, change, r.Generators, r.Modules); err != nil {
		return Affected{}, err
	}

	return r, nil
}

// generated returns the modules whose SDK code those of generators that are an
// SDK's write again for change, besides those of own, the ones whose own code it
// changes, or why they write the code of every module.
func (l *live) generated(
	ctx context.Context, change *core.Changeset, generators, own []string,
) (bindings []string, every string, err error) {
	so := since[*core.Changeset]{changes: []*core.Changeset{change}}
	source := treedirectory.Tree{Directory: l.source()}

	for _, name := range generators {
		r, ok, err := so.reach(ctx, source, name, l.Changed)
		if err != nil {
			return nil, "", err
		}

		switch {
		case !ok:
		case r.Every != "":
			return nil, r.Every, nil
		default:
			bindings = append(bindings, besides(own, r.Modules)...)
		}
	}

	return bindings, "", nil
}

// besides returns the modules of reached that are not among own, those whose own
// code changed.
func besides(own, reached []string) []string {
	var out []string

	for _, dir := range reached {
		if !slices.Contains(own, dir) {
			out = append(out, dir)
		}
	}

	return out
}

// generatedCode returns the patterns of the SDK code the generator of each SDK
// of builtins writes whole.
func generatedCode(builtins map[string]declarations.SDK) []string {
	var out []string

	for _, sdk := range slices.Sorted(maps.Keys(builtins)) {
		for _, o := range builtins[sdk].Generator.Outputs {
			if o.Kind == model.Exclusive {
				out = append(out, o.Paths...)
			}
		}
	}

	return out
}

// changedCode returns, for the directory of each module of code, the paths
// change changes among the patterns of its code. It asks of every module at
// once.
func changedCode(
	ctx context.Context, l *live, change *core.Changeset, code map[string][]string,
) (map[string][]string, error) {
	dirs := slices.Sorted(maps.Keys(code))
	paths := make([][]string, len(dirs))
	errs := make([]error, len(dirs))

	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Go(func() {
			c := change.Filter(core.ChangesetFilterOpts{Include: code[dir]})
			if paths[i], errs[i] = l.Changed(ctx, c); errs[i] != nil {
				errs[i] = fmt.Errorf("%s: %w", dir, errs[i])
			}
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(dirs))
	for i, dir := range dirs {
		out[dir] = paths[i]
	}

	return out, nil
}

// through returns, of the directories of the paths in byModule, the one whose
// paths are among the most modules', with how many: the directory a change
// affects the most modules through. Ties go to the first directory in order.
func through(byModule map[string][]string) (dir string, modules int) {
	affects := map[string]map[string]bool{}

	for module, paths := range byModule {
		for _, p := range paths {
			parent := path.Dir(p)
			if affects[parent] == nil {
				affects[parent] = map[string]bool{}
			}

			affects[parent][module] = true
		}
	}

	for _, d := range slices.Sorted(maps.Keys(affects)) {
		if n := len(affects[d]); n > modules {
			dir, modules = d, n
		}
	}

	return dir, modules
}

// String returns r for a pull request's summary, in Markdown: a line with
// what it affects, then the generators and modules it names, folded away.
func (r Affected) String() string {
	var b strings.Builder

	n := len(r.Generators)
	fmt.Fprintf(&b, "**Reconcile:** affects %d %s and generates the SDK code of ",
		n, plural(n, "generator"))

	if r.Every != "" {
		fmt.Fprintf(&b, "every module, %d, since %s", r.Of, r.Every)
	} else {
		fmt.Fprintf(&b, "%d of %d modules", len(r.Modules), r.Of)
	}

	if r.Every == "" && r.Most > 0 {
		fmt.Fprintf(&b, ", most through `%s` (%d)", r.Through, r.Most)
	}

	if users := len(r.Bindings); users > 0 {
		fmt.Fprintf(&b, ", and the client bindings of %d more %s", users, plural(users, "module"))
	}

	b.WriteString(".\n")

	for _, list := range []struct {
		what  string
		names []string
	}{
		{"Generators affected", r.Generators},
		{"Modules whose code the change affects", r.Modules},
		{"Modules whose client bindings are generated", r.Bindings},
	} {
		if len(list.names) == 0 {
			continue
		}

		fmt.Fprintf(&b, "\n<details><summary>%s</summary>\n\n", list.what)

		for _, name := range list.names {
			fmt.Fprintf(&b, "- `%s`%s\n", name, by(r.Reasons[name]))
		}

		b.WriteString("\n</details>\n")
	}

	return b.String()
}

// shownPaths is how many of the paths that affected a generator its line names.
const shownPaths = 3

// by returns what affected a generator, for its line: the first shownPaths of
// paths, and how many more, or nothing for no paths.
func by(paths []string) string {
	if len(paths) == 0 {
		return ""
	}

	shown := paths[:min(len(paths), shownPaths)]

	s := ", by `" + strings.Join(shown, "`, `") + "`"
	if more := len(paths) - len(shown); more > 0 {
		s += fmt.Sprintf(" and %d more", more)
	}

	return s
}

// plural returns noun, with an s unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}

	return noun + "s"
}
