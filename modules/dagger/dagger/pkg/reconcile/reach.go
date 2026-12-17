// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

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

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declared"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// Reached is what a change reaches of a reconcile, found before anything runs.
type Reached struct {
	// Generators are the generators the change wakes itself, sorted, but
	// those that run only with the network, as a reconcile without it leaves
	// them. What they write may wake more.
	Generators []string
	// Why holds, for each of Generators, the paths of the change that woke it,
	// sorted: those among what it reads, or of its code.
	Why map[string][]string
	// Modules are the directories of the modules whose code the change
	// reaches, sorted: the modules whose SDK code is generated again.
	Modules []string
	// Bindings are the directories of the modules, of those Modules leaves
	// out, that use one of Modules as a client, sorted: their client bindings
	// are generated again, since a client's bindings record where in its code
	// each function is.
	Bindings []string
	// Of is how many modules the workspace has.
	Of int
	// Through is the directory, of those the change touches, that reaches the
	// code of the most modules, and Most is how many it reaches.
	Through string
	Most    int
}

// Reach returns what change reaches of a reconcile of ws: the generators it
// wakes, as a reconcile wakes them, the modules whose code it reaches, as a
// generator's code is found, and the modules that use those as clients. A
// change to the SDK code an SDK's generator writes reaches no module,
// since what it was generated from reaches them.
func Reach(ctx context.Context, ws *core.Workspace, change *core.Changeset) (Reached, error) {
	l := &live{ws: ws}

	gens, err := l.generators(ctx)
	if err != nil {
		return Reached{}, err
	}

	pending := map[string]bool{}

	err = wake(ctx, l, change, gens, "", pending)
	if err != nil {
		return Reached{}, err
	}

	source := l.source()

	found, err := discovery.Discover(
		ctx, directory.Tree{Directory: source}, []string{workspace.GoEmbeds},
	)
	if err != nil {
		return Reached{}, err
	}

	code, err := declared.ModuleCode(ctx, source, found[workspace.GoEmbeds])
	if err != nil {
		return Reached{}, err
	}

	byModule, err := changedCode(ctx, l, change.Filter(core.ChangesetFilterOpts{
		Exclude: generatedCode(declared.Builtins()),
	}), code)
	if err != nil {
		return Reached{}, err
	}

	r := Reached{Of: len(code), Why: map[string][]string{}}

	for _, name := range woken(pending) {
		g := gens[name]
		if g.files.Network && !g.files.ChangeWakes {
			continue
		}

		paths, pathsErr := l.paths(ctx, change, slices.Concat(g.files.Read(), g.code))
		if pathsErr != nil {
			return Reached{}, fmt.Errorf("%s: %w", name, pathsErr)
		}

		r.Generators = append(r.Generators, name)
		r.Why[name] = paths
	}

	for dir, paths := range byModule {
		if len(paths) > 0 {
			r.Modules = append(r.Modules, dir)
		}
	}

	slices.Sort(r.Modules)
	r.Through, r.Most = through(byModule)

	config, err := source.File(workspace.Config).Contents(ctx)
	if err != nil {
		return Reached{}, fmt.Errorf("read %s: %w", workspace.Config, err)
	}

	clients, err := daggertoml.Clients(config)
	if err != nil {
		return Reached{}, err
	}

	r.Bindings = users(r.Modules, clients)

	return r, nil
}

// users returns, sorted, the directories of clients, by the module that uses
// them, whose modules use one of changed as a client and are not themselves
// among changed.
func users(changed []string, clients map[string][]string) []string {
	var out []string

	for dir, used := range clients {
		if slices.Contains(changed, dir) {
			continue
		}

		if slices.ContainsFunc(used, func(c string) bool { return slices.Contains(changed, c) }) {
			out = append(out, dir)
		}
	}

	slices.Sort(out)

	return out
}

// generatedCode returns the patterns of the SDK code the generator of each SDK
// of builtins writes whole.
func generatedCode(builtins map[string]workspace.Files) []string {
	var out []string

	for _, sdk := range slices.Sorted(maps.Keys(builtins)) {
		for _, o := range builtins[sdk].Outputs {
			if o.Kind == workspace.Exclusive {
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
			if paths[i], errs[i] = l.changed(ctx, c); errs[i] != nil {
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
// reaches the most modules through. Ties go to the first directory in order.
func through(byModule map[string][]string) (dir string, modules int) {
	reaches := map[string]map[string]bool{}

	for module, paths := range byModule {
		for _, p := range paths {
			parent := path.Dir(p)
			if reaches[parent] == nil {
				reaches[parent] = map[string]bool{}
			}

			reaches[parent][module] = true
		}
	}

	for _, d := range slices.Sorted(maps.Keys(reaches)) {
		if n := len(reaches[d]); n > modules {
			dir, modules = d, n
		}
	}

	return dir, modules
}

// String returns r for a pull request's summary, in Markdown: a line with
// what it reaches, then the generators and modules it names, folded away.
func (r Reached) String() string {
	var b strings.Builder

	n := len(r.Generators)
	fmt.Fprintf(&b, "**Reconcile:** wakes %d %s and generates the SDK code of %d of %d modules",
		n, plural(n, "generator"), len(r.Modules), r.Of)

	if r.Most > 0 {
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
		{"Generators woken", r.Generators},
		{"Modules whose SDK code is generated", r.Modules},
		{"Modules whose client bindings are generated", r.Bindings},
	} {
		if len(list.names) == 0 {
			continue
		}

		fmt.Fprintf(&b, "\n<details><summary>%s</summary>\n\n", list.what)

		for _, name := range list.names {
			fmt.Fprintf(&b, "- `%s`%s\n", name, by(r.Why[name]))
		}

		b.WriteString("\n</details>\n")
	}

	return b.String()
}

// shownPaths is how many of the paths that woke a generator its line names.
const shownPaths = 3

// by returns what woke a generator, for its line: the first shownPaths of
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
